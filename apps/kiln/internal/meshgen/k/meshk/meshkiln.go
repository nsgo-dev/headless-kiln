package meshk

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
	mklnDefaultPreset  = "beehive"
	mklnDefaultScale   = 1.0
	mklnDefaultGlow    = true
	mklnDefaultPots    = 4
	mklnDefaultChimney = 1.0
	mklnDefaultFinish  = "brick"
	mklnDefaultSeed    = int64(1)
)

const (
	mklnMatBody = iota
	mklnMatIron
	mklnMatEmber
	mklnMatTerracotta
	mklnMatWood
	mklnMatSteel
	mklnMatCount
)

var MeshkilnCommand = &clikit.Command{
	Name:    "meshkiln",
	Summary: "Generate procedural pottery, brick oven, studio, anagama, industrial rotary, brick beehive, tunnel anagama, and electric kiln GLBs",
	Define:  mklnDefine,
}

type mklnOptions struct {
	Preset  string
	Scale   float64
	Glow    bool
	Pots    int
	Chimney float64
	Finish  string
	Seed    int64
}

type mklnReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Glow      bool       `json:"glow"`
	Pots      int        `json:"pots"`
	Chimney   float64    `json:"chimney"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mklnResult struct {
	clikit.Result
	mklnReport
}

func mklnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		glow    bool
		pots    int
		chimney float64
		finish  string
		seed    int64
		asJSON  bool
		pottery mpklnFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mklnDefaultPreset, "kiln `style`: beehive, bottle, studio, anagama, brickoven, or rotary, or brick-beehive, tunnel-anagama or electric for the brick bottle kiln, wood-fired tunnel kiln and electric studio kiln with interior shelves, which take -width, -depth, -height and -open 1 to open the door or lid, and default to their own size, a closed door and -lit false")
	fs.Float64Var(&scale, "scale", mklnDefaultScale, "uniform `scale` factor (> 0)")
	fs.BoolVar(&glow, "lit", mklnDefaultGlow, "include glowing firemouth coals, embers, or burner glow")
	fs.IntVar(&pots, "pots", mklnDefaultPots, "number of terracotta ceramic vessels or amphorae beside kiln (0..8)")
	fs.Float64Var(&chimney, "chimney", mklnDefaultChimney, "chimney height `multiplier` (0.5..2.0)")
	fs.StringVar(&finish, "finish", mklnDefaultFinish, "surface `finish`: brick, clay, stone, steel, or weathered")
	fs.Int64Var(&seed, "seed", mklnDefaultSeed, "deterministic PRNG `seed` for pottery, ember, and masonry variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	pottery.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh kiln takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh kiln needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mpklnPresets[preset]; ok {
			return mpklnRun(a, set, mpklnArgs{preset: preset, lit: glow, seed: seed, out: outPath, asJSON: asJSON, flags: pottery})
		}
		switch preset {
		case "beehive", "bottle", "studio", "anagama", "brickoven", "rotary":
		default:
			return clikit.Usagef("-style must be beehive, bottle, studio, anagama, brickoven, rotary, brick-beehive, tunnel-anagama, or electric, got %q", preset)
		}
		for _, name := range mpklnOnly {
			if set[name] {
				return clikit.Usagef("-%s does not apply to -style %s", name, preset)
			}
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "brick", "clay", "stone", "steel", "weathered":
		default:
			return clikit.Usagef("-finish must be brick, clay, stone, steel, or weathered, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if pots < 0 || pots > 8 {
			return clikit.Usagef("-pots must be in [0, 8], got %d", pots)
		}
		if math.IsNaN(chimney) || math.IsInf(chimney, 0) || chimney < 0.5 || chimney > 2.0 {
			return clikit.Usagef("-chimney must be finite and in [0.5, 2.0], got %v", chimney)
		}

		opts := mklnOptions{
			Preset:  preset,
			Scale:   scale,
			Glow:    glow,
			Pots:    pots,
			Chimney: chimney,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := mklnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mklnResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshkiln"},
			mklnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, glow=%t, pots=%d, chimney=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Glow, rep.Pots, rep.Chimney, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mklnWriteGLB(outPath string, opts mklnOptions) (mklnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mklnReport{}, errors.New("gen mesh kiln: output path is required")
	}

	built, rep, err := mklnBuild(opts)
	if err != nil {
		return mklnReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mklnReport{}, fmt.Errorf("gen mesh kiln: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mklnReport{}, fmt.Errorf("gen mesh kiln: mkdir: %w", err)
	}
	if err := mklnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mklnReport{}, fmt.Errorf("gen mesh kiln: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mklnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshkiln-*.tmp")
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

// mklnBuild constructs the multi-material procedural kiln scene graph and report.
func mklnBuild(opts mklnOptions) (*scenemodel.Built, mklnReport, error) {
	var subs [mklnMatCount]*mklnSubmesh
	for i := range subs {
		subs[i] = &mklnSubmesh{}
	}

	rng := mklnNewRNG(opts.Seed ^ mklnHashString(opts.Preset) ^ mklnHashString(opts.Finish))

	switch opts.Preset {
	case "beehive":
		mklnBuildBeehive(subs, opts, rng)
	case "bottle":
		mklnBuildBottle(subs, opts, rng)
	case "studio":
		mklnBuildStudio(subs, opts, rng)
	case "anagama":
		mklnBuildAnagama(subs, opts, rng)
	case "brickoven":
		mklnBuildBrickOven(subs, opts, rng)
	case "rotary":
		mklnBuildRotary(subs, opts, rng)
	default:
		return nil, mklnReport{}, fmt.Errorf("gen mesh kiln: unsupported style %q", opts.Preset)
	}

	// Ground cleanly on Y=0 and apply uniform scale.
	bMin, _ := mklnCombinedBounds(subs[:]...)
	shiftY := -bMin[1]
	for _, sm := range subs {
		sm.groundAndScale(shiftY, opts.Scale)
	}

	mats := mklnBuildMaterials(opts)
	parts := make([]scenemodel.Part, 0, mklnMatCount)
	matNames := make([]string, 0, mklnMatCount)
	for i, sm := range subs {
		if len(sm.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.WithArea(sm.positions, sm.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mats[i],
		})
		matNames = append(matNames, mats[i].Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("kiln")
	if err := root.AddChild(node); err != nil {
		return nil, mklnReport{}, fmt.Errorf("gen mesh kiln: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"kiln": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "kiln",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax := mklnCombinedBounds(subs[:]...)
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mklnReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Glow:      opts.Glow,
		Pots:      opts.Pots,
		Chimney:   opts.Chimney,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mklnCleanVec3(bMin),
		BoundsMax: mklnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mklnBuildMaterials(opts mklnOptions) [mklnMatCount]scenemodel.Material {
	bodyColor := math3d.Vec4{X: 0.62, Y: 0.27, Z: 0.19, W: 1.0}
	bodyRough := float32(0.86)
	bodyMetal := float32(0.03)
	switch opts.Finish {
	case "brick":
		bodyColor = math3d.Vec4{X: 0.63, Y: 0.27, Z: 0.18, W: 1.0}
		bodyRough = 0.86
		bodyMetal = 0.03
	case "clay":
		bodyColor = math3d.Vec4{X: 0.66, Y: 0.49, Z: 0.34, W: 1.0}
		bodyRough = 0.90
		bodyMetal = 0.02
	case "stone":
		bodyColor = math3d.Vec4{X: 0.50, Y: 0.49, Z: 0.46, W: 1.0}
		bodyRough = 0.89
		bodyMetal = 0.04
	case "steel":
		bodyColor = math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.62, W: 1.0}
		bodyRough = 0.38
		bodyMetal = 0.82
	case "weathered":
		bodyColor = math3d.Vec4{X: 0.38, Y: 0.26, Z: 0.21, W: 1.0}
		bodyRough = 0.93
		bodyMetal = 0.05
	}

	emberBase := math3d.Vec4{X: 1.0, Y: 0.36, Z: 0.08, W: 1.0}
	emberEmit := math3d.Vec3{X: 2.8, Y: 0.85, Z: 0.14}
	if opts.Preset == "studio" {
		emberBase = math3d.Vec4{X: 1.0, Y: 0.44, Z: 0.12, W: 1.0}
		emberEmit = math3d.Vec3{X: 2.4, Y: 1.05, Z: 0.20}
	}

	steelBase := math3d.Vec4{X: 0.68, Y: 0.71, Z: 0.74, W: 1.0}
	steelRough := float32(0.30)
	if opts.Preset == "rotary" {
		steelBase = math3d.Vec4{X: 0.44, Y: 0.46, Z: 0.48, W: 1.0}
		steelRough = 0.48
	}
	if opts.Finish == "weathered" {
		steelBase.X *= 0.80
		steelBase.Y *= 0.76
		steelBase.Z *= 0.72
		steelRough = 0.58
	}

	return [mklnMatCount]scenemodel.Material{
		mklnMatBody: {
			Name:      "kiln_body",
			BaseColor: bodyColor,
			Roughness: bodyRough,
			Metallic:  bodyMetal,
		},
		mklnMatIron: {
			Name:      "kiln_iron",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
			Roughness: 0.44,
			Metallic:  0.86,
		},
		mklnMatEmber: {
			Name:      "kiln_ember",
			BaseColor: emberBase,
			Roughness: 0.35,
			Metallic:  0.02,
			Emissive:  emberEmit,
		},
		mklnMatTerracotta: {
			Name:      "kiln_terracotta",
			BaseColor: math3d.Vec4{X: 0.74, Y: 0.39, Z: 0.25, W: 1.0},
			Roughness: 0.74,
			Metallic:  0.02,
		},
		mklnMatWood: {
			Name:      "kiln_wood",
			BaseColor: math3d.Vec4{X: 0.46, Y: 0.30, Z: 0.18, W: 1.0},
			Roughness: 0.85,
			Metallic:  0.02,
		},
		mklnMatSteel: {
			Name:      "kiln_steel",
			BaseColor: steelBase,
			Roughness: steelRough,
			Metallic:  0.88,
		},
	}
}

// ---------------------------------------------------------------------------
// Preset builders
// ---------------------------------------------------------------------------

// mklnBuildBeehive generates a classic domed red-brick beehive pottery kiln
// banded with forged iron tension hoops, arched firemouth door with glowing
// coals, side chimney flue, stacked firewood, and terracotta pots.
func mklnBuildBeehive(subs [mklnMatCount]*mklnSubmesh, opts mklnOptions, rng *mklnRNG) {
	body := subs[mklnMatBody]
	iron := subs[mklnMatIron]
	ember := subs[mklnMatEmber]
	pot := subs[mklnMatTerracotta]
	wood := subs[mklnMatWood]

	const segs = 24

	// Stepped circular brick plinth and domed beehive body.
	profile := [][2]float64{
		{1.56, 0.00},
		{1.56, 0.16},
		{1.44, 0.18},
		{1.43, 0.70},
		{1.40, 1.20},
		{1.32, 1.55},
		{1.16, 1.90},
		{0.92, 2.22},
		{0.62, 2.46},
		{0.34, 2.60},
		{0.24, 2.66},
	}
	body.addLathe(0, 0, 0, profile, segs, 0, true, true)

	// Crown vent collar on top of dome.
	body.addLathe(0, 2.62, 0, [][2]float64{
		{0.28, 0.00},
		{0.26, 0.18},
		{0.30, 0.22},
		{0.22, 0.24},
	}, 16, 0, false, true)
	iron.addTorusBand(0, 2.74, 0, 0.275, 0.025, 0.035, 16)

	// Forged iron tension hoops belted around the kiln drum and springline.
	hoopYs := []struct {
		y, r float64
	}{
		{0.42, 1.445},
		{0.92, 1.425},
		{1.34, 1.375},
	}
	for idx, h := range hoopYs {
		iron.addTorusBand(0, h.y, 0, h.r, 0.028, 0.042, segs)
		// Turnbuckle tension lugs on left and right.
		for _, side := range []float64{-1, 1} {
			ang := side*math.Pi*0.5 + float64(idx)*0.12
			lx := math.Sin(ang) * (h.r + 0.035)
			lz := math.Cos(ang) * (h.r + 0.035)
			iron.addBox(lx, h.y, lz, 0.08, 0.09, 0.11)
		}
	}

	// Protruding arched firemouth vestibule on +Z.
	body.addArchTunnel(0, 0.0, 1.48, 0.96, 0.56, 0.44, 0.52, 12, 0)
	// Hearth floor sill.
	body.addBox(0, 0.08, 1.56, 1.04, 0.16, 0.62)

	// Forged iron arched firebox door frame & ajar iron door leaf.
	iron.addBox(-0.36, 0.46, 1.74, 0.06, 0.68, 0.08)
	iron.addBox(0.36, 0.46, 1.74, 0.06, 0.68, 0.08)
	iron.addBox(0.0, 0.80, 1.74, 0.78, 0.07, 0.08)
	// Slightly open iron firebox door hinged on the left (-X).
	iron.addRotBox(-0.46, 0.46, 1.94, 0.58, 0.62, 0.04, 0.68, 0, 0)
	// Iron handle and hinge straps on door.
	iron.addRotBox(-0.52, 0.58, 1.99, 0.14, 0.04, 0.06, 0.68, 0, 0)
	iron.addRotBox(-0.52, 0.34, 1.99, 0.14, 0.04, 0.06, 0.68, 0, 0)

	if opts.Glow {
		ember.addEmberBed(0, 0.17, 1.52, 0.34, 0.32, 0.14, 18, rng)
		// Inner glowing firebox core visible through the arch.
		ember.addBox(0, 0.36, 1.38, 0.56, 0.34, 0.12)
	}

	// Rear-left freestanding brick chimney stack connected by horizontal flue.
	chimX, chimZ := -1.25, -1.22
	chimH := 2.40 + 1.55*opts.Chimney
	// Horizontal flue duct from kiln base to chimney base.
	body.addRotBox(-0.88, 0.46, -0.86, 0.54, 0.56, 0.92, math.Pi*0.25, 0, 0)
	// Chimney plinth & tapered square brick shaft.
	body.addBox(chimX, 0.32, chimZ, 0.74, 0.64, 0.74)
	body.addCylinder(chimX, 0.64, chimZ, chimX, chimH, chimZ, 0.34, 0.22, 4, false, true)
	// Corbelled brick chimney crown and forged iron rain cap.
	body.addBox(chimX, chimH+0.06, chimZ, 0.50, 0.12, 0.50)
	iron.addTorusBand(chimX, chimH-0.18, chimZ, 0.25, 0.025, 0.035, 8)
	iron.addBox(chimX, chimH+0.24, chimZ, 0.54, 0.04, 0.54)
	for _, ox := range []float64{-0.18, 0.18} {
		for _, oz := range []float64{-0.18, 0.18} {
			iron.addBox(chimX+ox, chimH+0.17, chimZ+oz, 0.03, 0.14, 0.03)
		}
	}

	// Stacked firewood on the -X side.
	wood.addFirewoodStack(-1.95, 0.0, 0.55, 4, 3, 0.64, 0.068, 0.32, rng)

	// Terracotta pottery vessels arranged beside the kiln (+X / +Z).
	anchors := [][2]float64{
		{1.78, 0.85},
		{2.12, 0.42},
		{1.65, 1.32},
		{2.05, 1.08},
		{1.90, -0.15},
		{2.32, 0.78},
		{1.32, 1.82},
		{2.25, 0.05},
	}
	pot.addPotteryCluster(anchors, opts.Pots, rng, "amphora")
}

// mklnBuildBottle generates a tall historic Staffordshire brick bottle-oven
// pottery kiln with sweeping conical hovel chimney and arched firebox bays.
func mklnBuildBottle(subs [mklnMatCount]*mklnSubmesh, opts mklnOptions, rng *mklnRNG) {
	body := subs[mklnMatBody]
	iron := subs[mklnMatIron]
	ember := subs[mklnMatEmber]
	pot := subs[mklnMatTerracotta]

	const segs = 28
	chimTop := 3.05 + 2.85*opts.Chimney
	midNeck := 3.05 + 1.35*opts.Chimney

	// Classic Staffordshire bottle kiln profile: wide drum, curved shoulder,
	// sweeping tapered conical bottle chimney, flared brick lip.
	profile := [][2]float64{
		{1.86, 0.00},
		{1.86, 0.22},
		{1.72, 0.26},
		{1.68, 1.30},
		{1.62, 2.05},
		{1.42, 2.55},
		{1.12, 3.05},
		{0.78, midNeck},
		{0.50, chimTop - 0.18},
		{0.58, chimTop - 0.06},
		{0.56, chimTop},
		{0.44, chimTop},
	}
	body.addLathe(0, 0, 0, profile, segs, 0, true, true)

	// Forged iron reinforcement bands around the hovel and shoulder.
	bands := []struct{ y, r float64 }{
		{0.65, 1.715},
		{1.38, 1.685},
		{2.05, 1.630},
		{2.65, 1.385},
		{chimTop - 0.26, 0.535},
	}
	for _, b := range bands {
		iron.addTorusBand(0, b.y, 0, b.r, 0.026, 0.042, segs)
	}

	// Four radial arched firebox bays around the base (+Z, -Z, +X, -X).
	bays := []float64{0, math.Pi * 0.5, math.Pi, -math.Pi * 0.5}
	for i, yaw := range bays {
		sinY, cosY := math.Sin(yaw), math.Cos(yaw)
		bx := sinY * 1.66
		bz := cosY * 1.66
		body.addArchTunnel(bx, 0.0, bz, 0.88, 0.58, 0.40, 0.54, 10, yaw)

		// Iron firebox door plate and vent damper on each bay.
		dx := sinY * 1.92
		dz := cosY * 1.92
		if i == 0 {
			// Primary front loading bay is open with glowing coals inside.
			iron.addRotBox(dx-cosY*0.30, 0.46, dz+sinY*0.30, 0.06, 0.72, 0.07, yaw, 0, 0)
			iron.addRotBox(dx+cosY*0.30, 0.46, dz-sinY*0.30, 0.06, 0.72, 0.07, yaw, 0, 0)
			if opts.Glow {
				ember.addEmberBed(sinY*1.68, 0.14, cosY*1.68, 0.30, 0.28, 0.13, 14, rng)
				ember.addRotBox(sinY*1.55, 0.34, cosY*1.55, 0.52, 0.32, 0.10, yaw, 0, 0)
			}
		} else {
			// Side/rear fireboxes have slotted iron grate doors with subtle glow behind.
			iron.addRotBox(dx, 0.42, dz, 0.56, 0.60, 0.05, yaw, 0, 0)
			iron.addRotBox(dx, 0.62, dz, 0.62, 0.06, 0.08, yaw, 0, 0)
			if opts.Glow {
				ember.addRotBox(sinY*1.86, 0.34, cosY*1.86, 0.36, 0.22, 0.06, yaw, 0, 0)
			}
		}
	}

	// Terracotta vessels and saggar stacks beside the front-right.
	anchors := [][2]float64{
		{2.18, 1.05},
		{2.48, 0.65},
		{1.95, 1.55},
		{2.36, 1.38},
		{-2.12, 1.12},
		{-2.40, 0.70},
		{2.58, 0.15},
		{-1.90, 1.60},
	}
	pot.addPotteryCluster(anchors, opts.Pots, rng, "amphora")
}

// mklnBuildStudio generates a modern octagonal stainless-steel electric ceramic
// studio kiln with hinged lid, digital pyrometer control box, exhaust duct,
// and stacked kiln shelves with ceramic mugs/vessels.
func mklnBuildStudio(subs [mklnMatCount]*mklnSubmesh, opts mklnOptions, rng *mklnRNG) {
	body := subs[mklnMatBody]
	iron := subs[mklnMatIron]
	ember := subs[mklnMatEmber]
	pot := subs[mklnMatTerracotta]
	steel := subs[mklnMatSteel]

	const oct = 8
	const yawOff = math.Pi / 8.0

	// Heavy-duty steel leg stand (4 square tubular legs + ring frame).
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		lx := math.Sin(ang) * 0.44
		lz := math.Cos(ang) * 0.44
		iron.addBox(lx, 0.16, lz, 0.06, 0.32, 0.06)
		// Rubber leveling foot.
		iron.addBox(lx, 0.02, lz, 0.09, 0.04, 0.09)
	}
	iron.addLathe(0, 0.28, 0, [][2]float64{
		{0.52, 0.00},
		{0.52, 0.05},
		{0.44, 0.05},
		{0.44, 0.00},
	}, oct, yawOff, true, true)

	// Octagonal stainless-steel studio kiln chamber jacket.
	steel.addLathe(0, 0.33, 0, [][2]float64{
		{0.58, 0.00},
		{0.58, 0.96},
		{0.54, 0.98},
	}, oct, yawOff, true, true)

	// Refractory insulating firebrick rim visible at the seam.
	body.addLathe(0, 1.29, 0, [][2]float64{
		{0.55, 0.00},
		{0.55, 0.06},
	}, oct, yawOff, false, true)

	// Stainless clamping tension bands around upper and lower jacket.
	iron.addTorusBand(0, 0.46, 0, 0.59, 0.015, 0.024, oct)
	iron.addTorusBand(0, 0.84, 0, 0.59, 0.015, 0.024, oct)
	iron.addTorusBand(0, 1.20, 0, 0.59, 0.015, 0.024, oct)

	// Octagonal hinged stainless-steel lid on top.
	steel.addLathe(0, 1.35, 0, [][2]float64{
		{0.60, 0.00},
		{0.60, 0.11},
		{0.56, 0.13},
	}, oct, yawOff, true, true)
	// Rear spring-assisted hinge assembly (-Z) and front handle (+Z).
	iron.addBox(0, 1.33, -0.60, 0.34, 0.18, 0.08)
	iron.addCylinder(-0.18, 1.42, -0.64, 0.18, 1.42, -0.64, 0.022, 0.022, 8, true, true)
	// Front lid lift handle.
	iron.addBox(-0.12, 1.43, 0.61, 0.025, 0.025, 0.08)
	iron.addBox(0.12, 1.43, 0.61, 0.025, 0.025, 0.08)
	iron.addBox(0.0, 1.43, 0.66, 0.28, 0.028, 0.028)

	// Side-mounted digital pyrometer & thermocouple control box (+X).
	steel.addBox(0.66, 0.86, 0.0, 0.18, 0.52, 0.30)
	// Angled controller keypad/display bezel on top-front of control box.
	iron.addRotBox(0.75, 1.02, 0.04, 0.04, 0.16, 0.22, 0, 0, -0.22)
	// Ceramic peephole plugs on front-left facet.
	body.addCylinder(-0.42, 0.64, 0.34, -0.50, 0.64, 0.40, 0.032, 0.026, 10, true, true)
	body.addCylinder(-0.42, 0.98, 0.34, -0.50, 0.98, 0.40, 0.032, 0.026, 10, true, true)

	if opts.Glow {
		// Glowing digital pyrometer readout & element-on indicator.
		ember.addRotBox(0.77, 1.03, 0.04, 0.015, 0.07, 0.14, 0, 0, -0.22)
		// Subtle warm orange glow peeking through the lid crack and peepholes.
		ember.addLathe(0, 1.31, 0, [][2]float64{
			{0.562, 0.00},
			{0.562, 0.025},
		}, oct, yawOff, false, false)
	}

	// Rear galvanized downdraft exhaust vent stack (height scaled by -chimney).
	ventH := 1.45 + 0.95*opts.Chimney
	steel.addCylinder(-0.22, 0.36, -0.66, -0.22, ventH, -0.66, 0.075, 0.075, 14, true, true)
	iron.addTorusBand(-0.22, ventH-0.06, -0.66, 0.085, 0.015, 0.022, 12)
	// Horizontal elbow into base plenum.
	steel.addCylinder(-0.22, 0.38, -0.66, -0.10, 0.38, -0.44, 0.065, 0.065, 12, true, true)

	// Stacked kiln shelves on refractory stilts beside the kiln (-X side).
	shelfX, shelfZ := -1.02, 0.10
	for tier := 0; tier < 3; tier++ {
		sy := 0.03 + float64(tier)*0.24
		body.addLathe(shelfX, sy, shelfZ, [][2]float64{
			{0.34, 0.00},
			{0.34, 0.028},
		}, oct, yawOff, true, true)
		if tier < 2 {
			for k := 0; k < 3; k++ {
				ang := float64(k)*math.Pi*2.0/3.0 + 0.3
				px := shelfX + math.Sin(ang)*0.24
				pz := shelfZ + math.Cos(ang)*0.24
				body.addBox(px, sy+0.13, pz, 0.04, 0.21, 0.04)
			}
		}
	}

	// Ceramic mugs, bowls, and vases arranged on top shelf and beside kiln.
	anchors := [][2]float64{
		{shelfX - 0.08, shelfZ + 0.06},
		{shelfX + 0.12, shelfZ - 0.08},
		{0.92, 0.56},
		{1.14, 0.30},
		{0.82, 0.88},
		{-0.96, 0.72},
		{-1.22, 0.52},
		{1.08, -0.22},
	}
	for i := 0; i < opts.Pots && i < len(anchors); i++ {
		baseY := 0.0
		if i < 2 {
			baseY = 0.54 // Sitting on top kiln shelf.
		}
		pot.addStudioVessel(anchors[i][0], baseY, anchors[i][1], i, rng)
	}
}

// mklnBuildAnagama generates a traditional rustic earthen/clay arched tunnel
// hillside wood-fired kiln with stacked firewood logs and stoneware pots.
func mklnBuildAnagama(subs [mklnMatCount]*mklnSubmesh, opts mklnOptions, rng *mklnRNG) {
	body := subs[mklnMatBody]
	iron := subs[mklnMatIron]
	ember := subs[mklnMatEmber]
	pot := subs[mklnMatTerracotta]
	wood := subs[mklnMatWood]

	// Stepped earthen hillside embankment pad rising toward the rear (-Z).
	const steps = 6
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps-1)
		z := 1.45 - t*2.90
		h := 0.16 + t*0.58
		w := 2.35 - t*0.20 + rng.rangeFloat(-0.04, 0.04)
		body.addBox(0, h*0.5, z, w, h, 0.68)
	}

	// Arched clay tunnel chamber climbing the slope from +Z (stoking mouth) to -Z (flue).
	const ribs = 7
	for i := 0; i < ribs; i++ {
		t := float64(i) / float64(ribs-1)
		z := 1.32 - t*2.55
		baseY := 0.12 + t*0.56
		// Widest in the belly, tapering toward the rear flue.
		belly := math.Sin(t * math.Pi)
		w := 1.38 + belly*0.36 - t*0.26
		archR := 0.56 + belly*0.18 - t*0.10
		wallH := 0.34 + belly*0.08
		body.addArchTunnel(0, baseY, z, w, wallH, archR, 0.48, 12, 0)
	}

	// Front stoking firebox portal with iron damper lintel.
	body.addArchTunnel(0, 0.0, 1.56, 1.12, 0.44, 0.44, 0.42, 12, 0)
	iron.addBox(-0.38, 0.38, 1.76, 0.06, 0.58, 0.08)
	iron.addBox(0.38, 0.38, 1.76, 0.06, 0.58, 0.08)
	iron.addBox(0.0, 0.68, 1.76, 0.84, 0.07, 0.09)

	// Side stoking ports with brick plugs along +X flank.
	for _, pz := range []float64{0.45, -0.35} {
		py := 0.48 + (1.32-pz)*0.18
		iron.addBox(0.84, py, pz, 0.12, 0.20, 0.22)
	}

	if opts.Glow {
		ember.addEmberBed(0, 0.15, 1.52, 0.34, 0.32, 0.14, 16, rng)
		ember.addBox(0, 0.34, 1.40, 0.56, 0.30, 0.12)
	}

	// Rear clay/brick chimney rising at the upper end (-Z).
	chimBaseY := 0.72
	chimH := chimBaseY + 1.50*opts.Chimney
	body.addCylinder(0, chimBaseY, -1.48, 0, chimH, -1.48, 0.34, 0.23, 8, false, true)
	iron.addTorusBand(0, chimH-0.14, -1.48, 0.255, 0.022, 0.032, 8)
	// Sliding iron damper blade protruding from chimney neck.
	iron.addBox(0.18, chimBaseY+0.42, -1.48, 0.48, 0.03, 0.24)

	// Generous cord of split pine firewood beside the stoking mouth (-X/+Z).
	wood.addFirewoodStack(-1.55, 0.0, 1.15, 5, 4, 0.72, 0.065, 0.18, rng)

	// Rustic ceramic jars arranged on the +X side.
	anchors := [][2]float64{
		{1.58, 1.12},
		{1.92, 0.78},
		{1.48, 1.62},
		{1.88, 1.38},
		{1.72, 0.25},
		{2.12, 1.05},
		{1.22, 1.98},
		{2.05, 0.40},
	}
	pot.addPotteryCluster(anchors, opts.Pots, rng, "amphora")
}

// mklnBuildBrickOven generates a medieval village cobblestone-and-brick
// wood-fired oven kiln on a masonry base with firewood alcove, wooden peel,
// and glowing hearth.
func mklnBuildBrickOven(subs [mklnMatCount]*mklnSubmesh, opts mklnOptions, rng *mklnRNG) {
	body := subs[mklnMatBody]
	iron := subs[mklnMatIron]
	ember := subs[mklnMatEmber]
	pot := subs[mklnMatTerracotta]
	wood := subs[mklnMatWood]

	// Masonry pedestal base with open firewood alcove underneath.
	// Left, right, and rear masonry piers.
	body.addBox(-0.68, 0.46, 0.0, 0.44, 0.92, 1.68)
	body.addBox(0.68, 0.46, 0.0, 0.44, 0.92, 1.68)
	body.addBox(0.0, 0.46, -0.62, 1.00, 0.92, 0.44)
	// Masonry arch lintel spanning the firewood alcove front.
	body.addBox(0.0, 0.84, 0.64, 1.04, 0.16, 0.40)

	// Projecting hearth slab/tabletop at y=0.92..1.04.
	body.addBox(0.0, 0.98, 0.08, 1.96, 0.12, 1.88)

	// Firewood neatly stacked inside the lower alcove.
	wood.addFirewoodStack(0.0, 0.0, 0.12, 5, 3, 0.86, 0.068, 0, rng)

	// Domed brick oven vault seated on the hearth slab.
	domeProfile := [][2]float64{
		{0.84, 0.00},
		{0.83, 0.24},
		{0.76, 0.50},
		{0.62, 0.72},
		{0.42, 0.88},
		{0.18, 0.96},
		{0.00, 0.98},
	}
	body.addLathe(0, 1.04, -0.06, domeProfile, 22, 0, true, false)

	// Protruding arched brick oven mouth on +Z.
	body.addArchTunnel(0, 1.04, 0.72, 0.84, 0.26, 0.34, 0.42, 12, 0)
	// Forged iron half-open oven door & hinges.
	iron.addBox(-0.34, 1.28, 0.92, 0.05, 0.44, 0.06)
	iron.addBox(0.34, 1.28, 0.92, 0.05, 0.44, 0.06)
	iron.addRotBox(-0.42, 1.28, 1.08, 0.48, 0.42, 0.035, 0.75, 0, 0)
	iron.addRotBox(-0.46, 1.28, 1.12, 0.10, 0.035, 0.05, 0.75, 0, 0)

	if opts.Glow {
		ember.addEmberBed(0, 1.06, 0.46, 0.34, 0.36, 0.11, 14, rng)
		ember.addBox(0, 1.22, 0.32, 0.50, 0.24, 0.12)
	}

	// Front-throat brick chimney stack rising above the arch.
	chimBaseY := 1.66
	chimH := chimBaseY + 1.15*opts.Chimney
	body.addBox(0, (chimBaseY+chimH)*0.5, 0.66, 0.38, chimH-chimBaseY, 0.38)
	body.addBox(0, chimH+0.05, 0.66, 0.48, 0.10, 0.48)
	iron.addBox(0, chimH+0.20, 0.66, 0.52, 0.035, 0.52)
	for _, ox := range []float64{-0.16, 0.16} {
		for _, oz := range []float64{-0.16, 0.16} {
			iron.addBox(ox, chimH+0.14, 0.66+oz, 0.025, 0.12, 0.025)
		}
	}

	// Long-handled wooden baker's peel leaning against the right masonry pier.
	wood.addCylinder(1.16, 0.02, 0.78, 0.98, 1.68, 0.52, 0.022, 0.022, 8, true, true)
	wood.addRotBox(1.14, 0.22, 0.75, 0.34, 0.42, 0.024, 0.28, -0.14, 0.10)

	// Rustic terracotta crocks and jugs beside the oven.
	anchors := [][2]float64{
		{-1.32, 0.62},
		{-1.58, 0.25},
		{-1.22, 1.05},
		{1.48, 0.18},
		{1.65, -0.22},
		{-1.50, -0.20},
		{1.45, 0.68},
		{-1.72, 0.72},
	}
	pot.addPotteryCluster(anchors, opts.Pots, rng, "amphora")
}

// mklnBuildRotary generates an industrial tilted cylindrical steel rotary
// cement/lime kiln on massive roller trunnion piers with girth gear, firing
// hood, and exhaust stack.
func mklnBuildRotary(subs [mklnMatCount]*mklnSubmesh, opts mklnOptions, rng *mklnRNG) {
	body := subs[mklnMatBody]
	iron := subs[mklnMatIron]
	ember := subs[mklnMatEmber]
	pot := subs[mklnMatTerracotta]
	steel := subs[mklnMatSteel]

	// Rotary drum axis: tilted gently upward from discharge (+Z) to feed (-Z).
	const (
		zFront = 2.45
		yFront = 1.42
		zBack  = -2.45
		yBack  = 1.82
		drumR  = 0.64
	)

	// Main tilted cylindrical steel rotary drum.
	steel.addCylinder(0, yFront, zFront, 0, yBack, zBack, drumR, drumR, 24, true, true)

	// Two massive masonry/concrete trunnion support piers at z=+1.35 and z=-1.35.
	pierZs := []float64{1.35, -1.35}
	for _, pz := range pierZs {
		t := (zFront - pz) / (zFront - zBack)
		axisY := yFront + t*(yBack-yFront)
		pierTop := axisY - drumR - 0.22
		// Stepped concrete/brick trunnion pier.
		body.addBox(0, pierTop*0.5, pz, 2.05, pierTop, 0.92)
		body.addBox(0, 0.12, pz, 2.28, 0.24, 1.14)
		// Twin forged iron trunnion rollers cradling the riding ring.
		for _, sx := range []float64{-0.56, 0.56} {
			iron.addCylinder(sx, pierTop+0.20, pz-0.28, sx, pierTop+0.20, pz+0.28, 0.22, 0.22, 16, true, true)
			iron.addBox(sx, pierTop+0.08, pz, 0.26, 0.18, 0.68)
		}
		// Heavy forged iron riding ring (tyre) wrapping the rotary drum at the pier.
		t0 := (zFront - (pz + 0.18)) / (zFront - zBack)
		t1 := (zFront - (pz - 0.18)) / (zFront - zBack)
		iron.addCylinder(
			0, yFront+t0*(yBack-yFront), pz+0.18,
			0, yFront+t1*(yBack-yFront), pz-0.18,
			drumR+0.10, drumR+0.10, 24, true, true,
		)
	}

	// Central girth gear ring + drive motor housing at z=0.0.
	midY := (yFront + yBack) * 0.5
	iron.addCylinder(0, midY-0.015, 0.16, 0, midY+0.015, -0.16, drumR+0.15, drumR+0.15, 24, true, true)
	// Side drive motor & gearbox pedestal (+X).
	body.addBox(1.18, 0.42, 0.0, 0.92, 0.84, 0.88)
	iron.addBox(1.06, 0.98, 0.0, 0.66, 0.42, 0.64)
	steel.addCylinder(1.22, 1.02, -0.34, 1.22, 1.02, 0.34, 0.20, 0.20, 14, true, true)

	// Front firing hood (+Z end) with burner lance & inspection port.
	steel.addBox(0, 1.10, zFront+0.50, 1.62, 2.20, 0.96)
	body.addBox(0, 0.12, zFront+0.50, 1.82, 0.24, 1.16)
	// Burner fuel pipe entering front hood.
	iron.addCylinder(0, yFront, zFront+0.96, 0, yFront, zFront+1.45, 0.13, 0.11, 12, true, true)
	iron.addTorusBand(0, yFront, zFront+1.16, 0.15, 0.03, 0.03, 12)
	if opts.Glow {
		// Glowing burner sight port and clinker discharge throat.
		ember.addBox(0, yFront, zFront+0.99, 0.32, 0.24, 0.06)
		ember.addBox(0, 0.56, zFront+0.99, 0.56, 0.28, 0.06)
	}

	// Rear feed housing & tall industrial steel exhaust stack (-Z end).
	steel.addBox(0, 1.38, zBack-0.52, 1.72, 2.76, 1.02)
	body.addBox(0, 0.12, zBack-0.52, 1.92, 0.24, 1.22)
	stackTop := 2.76 + 2.40*opts.Chimney
	steel.addCylinder(0, 2.76, zBack-0.52, 0, stackTop, zBack-0.52, 0.46, 0.34, 18, false, true)
	iron.addTorusBand(0, 2.86, zBack-0.52, 0.49, 0.035, 0.045, 18)
	iron.addTorusBand(0, stackTop-0.12, zBack-0.52, 0.37, 0.03, 0.04, 18)

	// Refractory ceramic crucibles/vessels arranged along the +X service apron.
	anchors := [][2]float64{
		{1.56, 2.15},
		{1.88, 1.82},
		{1.48, 2.65},
		{1.82, 2.42},
		{1.62, -1.95},
		{1.94, -2.28},
		{-1.56, 2.10},
		{-1.84, 1.75},
	}
	pot.addPotteryCluster(anchors, opts.Pots, rng, "amphora")
}

// ---------------------------------------------------------------------------
// Submesh geometry helpers
// ---------------------------------------------------------------------------

type mklnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mklnSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mklnNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mklnSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mklnSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mklnSubmesh) groundAndScale(shiftY, scale float64) {
	for i := range m.positions {
		p := m.positions[i]
		m.positions[i] = math3d.Vec3{
			X: float32(float64(p.X) * scale),
			Y: float32((float64(p.Y) + shiftY) * scale),
			Z: float32(float64(p.Z) * scale),
		}
	}
}

func (m *mklnSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mklnSubmesh) addRotBox(cx, cy, cz, sx, sy, sz, yaw, pitch, roll float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	type face struct {
		n [3]float64
		v [4][3]float64
	}
	faces := []face{
		{n: [3]float64{0, 0, 1}, v: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{n: [3]float64{0, 0, -1}, v: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{n: [3]float64{1, 0, 0}, v: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{n: [3]float64{-1, 0, 0}, v: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, 1, 0}, v: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, -1, 0}, v: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uv := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := mklnRotateEuler(f.n[0], f.n[1], f.n[2], yaw, pitch, roll)
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			rx, ry, rz := mklnRotateEuler(f.v[i][0], f.v[i][1], f.v[i][2], yaw, pitch, roll)
			ids[i] = m.addVertex(cx+rx, cy+ry, cz+rz, nx, ny, nz, uv[i][0], uv[i][1])
		}
		m.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (m *mklnSubmesh) addLathe(cx, cy, cz float64, profile [][2]float64, segs int, yawOff float64, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	// Compute per-ring radial/vertical outward normals from profile slope.
	profNormals := make([][2]float64, len(profile))
	for i := range profile {
		var dr, dy float64
		switch {
		case i == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case i == len(profile)-1:
			dr = profile[i][0] - profile[i-1][0]
			dy = profile[i][1] - profile[i-1][1]
		default:
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Outward normal for ascending profile is (+dy, -dr).
		nr, ny := dy, -dr
		l := math.Hypot(nr, ny)
		if l < 1e-9 {
			nr, ny = 1, 0
		} else {
			nr /= l
			ny /= l
		}
		profNormals[i] = [2]float64{nr, ny}
	}

	ringStride := segs + 1
	baseIdx := uint32(len(m.positions))
	for ri, pt := range profile {
		r, y := pt[0], pt[1]
		vCoord := float64(ri) / float64(len(profile)-1)
		nr, ny := profNormals[ri][0], profNormals[ri][1]
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := yawOff + uCoord*2.0*math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := cx + r*sa
			py := cy + y
			pz := cz + r*ca
			m.addVertex(px, py, pz, nr*sa, ny, nr*ca, uCoord, vCoord)
		}
	}

	for ri := 0; ri < len(profile)-1; ri++ {
		r0 := baseIdx + uint32(ri*ringStride)
		r1 := baseIdx + uint32((ri+1)*ringStride)
		for s := 0; s < segs; s++ {
			a := r0 + uint32(s)
			b := r0 + uint32(s+1)
			c := r1 + uint32(s+1)
			d := r1 + uint32(s)
			m.addQuad(a, b, c, d)
		}
	}

	if capBottom && profile[0][0] > 1e-4 {
		r, y := profile[0][0], profile[0][1]
		center := m.addVertex(cx, cy+y, cz, 0, -1, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for s := 0; s <= segs; s++ {
			ang := yawOff + float64(s)/float64(segs)*2.0*math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+r*sa, cy+y, cz+r*ca, 0, -1, 0, 0.5+0.5*sa, 0.5+0.5*ca)
		}
		for s := 0; s < segs; s++ {
			m.addTri(center, ringStart+uint32(s+1), ringStart+uint32(s))
		}
	}

	if capTop && profile[len(profile)-1][0] > 1e-4 {
		last := profile[len(profile)-1]
		r, y := last[0], last[1]
		center := m.addVertex(cx, cy+y, cz, 0, 1, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for s := 0; s <= segs; s++ {
			ang := yawOff + float64(s)/float64(segs)*2.0*math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+r*sa, cy+y, cz+r*ca, 0, 1, 0, 0.5+0.5*sa, 0.5+0.5*ca)
		}
		for s := 0; s < segs; s++ {
			m.addTri(center, ringStart+uint32(s), ringStart+uint32(s+1))
		}
	}
}

func (m *mklnSubmesh) addTorusBand(cx, cy, cz, majorR, halfW, halfH float64, segs int) {
	inner := math.Max(0.01, majorR-halfW)
	outer := majorR + halfW
	profile := [][2]float64{
		{inner, -halfH},
		{outer, -halfH},
		{outer, halfH},
		{inner, halfH},
		{inner, -halfH},
	}
	m.addLathe(cx, cy, cz, profile, segs, 0, false, false)
}

func (m *mklnSubmesh) addCylinder(x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	// Build orthonormal basis (u, v, axis).
	upX, upY, upZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.95 {
		upX, upY, upZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mklnNormalize3(mklnCross(upX, upY, upZ, ax, ay, az))
	vx, vy, vz := mklnNormalize3(mklnCross(ax, ay, az, ux, uy, uz))

	slope := (r0 - r1) / length
	baseIdx := uint32(len(m.positions))
	for ring := 0; ring < 2; ring++ {
		var cx, cy, cz, r, vCoord float64
		if ring == 0 {
			cx, cy, cz, r, vCoord = x0, y0, z0, r0, 0
		} else {
			cx, cy, cz, r, vCoord = x1, y1, z1, r1, 1
		}
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := uCoord * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			nx, ny, nz := mklnNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)
			m.addVertex(cx+rx*r, cy+ry*r, cz+rz*r, nx, ny, nz, uCoord, vCoord)
		}
	}
	stride := uint32(segs + 1)
	for s := 0; s < segs; s++ {
		a := baseIdx + uint32(s)
		b := baseIdx + uint32(s+1)
		c := baseIdx + stride + uint32(s+1)
		d := baseIdx + stride + uint32(s)
		m.addQuad(a, b, c, d)
	}

	if cap0 && r0 > 1e-4 {
		center := m.addVertex(x0, y0, z0, -ax, -ay, -az, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			m.addVertex(x0+rx*r0, y0+ry*r0, z0+rz*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(center, ringStart+uint32(s+1), ringStart+uint32(s))
		}
	}

	if cap1 && r1 > 1e-4 {
		center := m.addVertex(x1, y1, z1, ax, ay, az, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			m.addVertex(x1+rx*r1, y1+ry*r1, z1+rz*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(center, ringStart+uint32(s), ringStart+uint32(s+1))
		}
	}
}

// addArchTunnel builds a solid masonry vaulted arch tunnel oriented by yaw.
func (m *mklnSubmesh) addArchTunnel(cx, baseY, cz, width, wallH, archR, depth float64, segs int, yaw float64) {
	if segs < 4 {
		segs = 4
	}
	halfW := width * 0.5
	innerR := math.Min(archR*0.72, halfW*0.72)
	outerR := math.Max(archR, halfW)
	halfD := depth * 0.5

	// Left and right vertical jamb walls.
	wallT := math.Max(0.10, halfW-innerR)
	for _, side := range []float64{-1, 1} {
		lx := side * (innerR + wallT*0.5)
		rx, _, rz := mklnRotateEuler(lx, 0, 0, yaw, 0, 0)
		m.addRotBox(cx+rx, baseY+wallH*0.5, cz+rz, wallT, wallH, depth, yaw, 0, 0)
	}

	// Semicircular vaulted arch voussoir segments spanning from angle 0 to Pi.
	springY := baseY + wallH
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * math.Pi
		a1 := float64(i+1) / float64(segs) * math.Pi
		midA := 0.5 * (a0 + a1)
		midR := 0.5 * (innerR + outerR)
		thick := math.Max(0.08, outerR-innerR)
		arcLen := midR*(a1-a0) + 0.025

		lx := math.Cos(midA) * midR
		ly := math.Sin(midA) * midR
		wx, _, wz := mklnRotateEuler(lx, 0, 0, yaw, 0, 0)
		// Roll aligns box tangent to the arch curve.
		m.addRotBox(cx+wx, springY+ly, cz+wz, arcLen, thick, depth, yaw, 0, midA-math.Pi*0.5)
	}

	// Subtle rear masonry backing cap at -halfD if needed is left open for hearth depth;
	// add threshold keystone accent at front crown (+halfD).
	kx, _, kz := mklnRotateEuler(0, 0, halfD*0.92, yaw, 0, 0)
	m.addRotBox(cx+kx, springY+outerR*0.96, cz+kz, 0.14, 0.16, 0.10, yaw, 0, 0)
}

func (m *mklnSubmesh) addEmberBed(cx, y, cz, rx, rz, height float64, count int, rng *mklnRNG) {
	// Base glowing ember mound.
	m.addLathe(cx, y, cz, [][2]float64{
		{math.Max(rx, rz), 0.00},
		{math.Max(rx, rz) * 0.72, height * 0.65},
		{0.02, height},
	}, 12, 0, false, false)
	// Scattered faceted glowing coal chunks.
	for i := 0; i < count; i++ {
		ang := rng.rangeFloat(0, 2.0*math.Pi)
		rad := math.Sqrt(rng.nextFloat()) * 0.85
		px := cx + math.Cos(ang)*rx*rad
		pz := cz + math.Sin(ang)*rz*rad
		s := rng.rangeFloat(0.045, 0.095)
		m.addRotBox(px, y+height*0.55+s*0.35, pz, s*1.2, s*0.75, s, rng.rangeFloat(0, 3.14), rng.rangeFloat(-0.4, 0.4), rng.rangeFloat(-0.4, 0.4))
	}
}

func (m *mklnSubmesh) addFirewoodStack(cx, baseY, cz float64, cols, rows int, logLen, logRad, yaw float64, rng *mklnRNG) {
	spacing := logRad * 2.04
	for r := 0; r < rows; r++ {
		n := cols - r
		if n < 1 {
			break
		}
		rowW := float64(n-1) * spacing
		ly := baseY + logRad + float64(r)*logRad*1.76
		for c := 0; c < n; c++ {
			lx := -rowW*0.5 + float64(c)*spacing + rng.rangeFloat(-0.008, 0.008)
			halfL := logLen*0.5 + rng.rangeFloat(-0.03, 0.03)
			x0, _, z0 := mklnRotateEuler(lx, 0, -halfL, yaw, 0, 0)
			x1, _, z1 := mklnRotateEuler(lx, 0, halfL, yaw, 0, 0)
			rad := logRad * rng.rangeFloat(0.90, 1.08)
			m.addCylinder(cx+x0, ly, cz+z0, cx+x1, ly, cz+z1, rad, rad*0.95, 7, true, true)
		}
	}
}

func (m *mklnSubmesh) addPotteryCluster(anchors [][2]float64, count int, rng *mklnRNG, style string) {
	for i := 0; i < count && i < len(anchors); i++ {
		px, pz := anchors[i][0], anchors[i][1]
		scale := rng.rangeFloat(0.84, 1.18)
		kind := i % 3
		if style == "amphora" {
			switch kind {
			case 0:
				// Classic belly amphora with flared lip.
				prof := [][2]float64{
					{0.10 * scale, 0.00},
					{0.19 * scale, 0.14 * scale},
					{0.21 * scale, 0.30 * scale},
					{0.13 * scale, 0.44 * scale},
					{0.09 * scale, 0.54 * scale},
					{0.13 * scale, 0.60 * scale},
					{0.11 * scale, 0.61 * scale},
				}
				m.addLathe(px, 0, pz, prof, 14, rng.rangeFloat(0, 1.5), true, true)
			case 1:
				// Wide low terracotta bowl/basin.
				prof := [][2]float64{
					{0.13 * scale, 0.00},
					{0.23 * scale, 0.14 * scale},
					{0.25 * scale, 0.25 * scale},
					{0.22 * scale, 0.27 * scale},
				}
				m.addLathe(px, 0, pz, prof, 14, rng.rangeFloat(0, 1.5), true, true)
			default:
				// Tall narrow storage jar.
				prof := [][2]float64{
					{0.11 * scale, 0.00},
					{0.16 * scale, 0.22 * scale},
					{0.17 * scale, 0.42 * scale},
					{0.11 * scale, 0.52 * scale},
					{0.13 * scale, 0.56 * scale},
				}
				m.addLathe(px, 0, pz, prof, 14, rng.rangeFloat(0, 1.5), true, true)
			}
		}
	}
}

func (m *mklnSubmesh) addStudioVessel(px, baseY, pz float64, variant int, rng *mklnRNG) {
	s := rng.rangeFloat(0.88, 1.12)
	switch variant % 3 {
	case 0:
		// Ceramic studio mug/tumbler.
		m.addLathe(px, baseY, pz, [][2]float64{
			{0.055 * s, 0.00},
			{0.062 * s, 0.11 * s},
			{0.058 * s, 0.13 * s},
		}, 12, 0, true, true)
	case 1:
		// Modern tapered ceramic vase.
		m.addLathe(px, baseY, pz, [][2]float64{
			{0.065 * s, 0.00},
			{0.115 * s, 0.12 * s},
			{0.070 * s, 0.26 * s},
			{0.082 * s, 0.30 * s},
		}, 14, 0, true, true)
	default:
		// Wide ceramic studio bowl.
		m.addLathe(px, baseY, pz, [][2]float64{
			{0.08 * s, 0.00},
			{0.15 * s, 0.09 * s},
			{0.16 * s, 0.14 * s},
		}, 14, 0, true, true)
	}
}

// ---------------------------------------------------------------------------
// Math & deterministic PRNG utilities
// ---------------------------------------------------------------------------

type mklnRNG struct {
	state uint64
}

func mklnNewRNG(seed int64) *mklnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mklnRNG{state: s}
}

func (r *mklnRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mklnRNG) nextFloat() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mklnRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.nextFloat()*(hi-lo)
}

func mklnHashString(s string) int64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return int64(h)
}

func mklnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mklnCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mklnRotateEuler(x, y, z, yaw, pitch, roll float64) (float64, float64, float64) {
	if roll != 0 {
		cr, sr := math.Cos(roll), math.Sin(roll)
		x, y = x*cr-y*sr, x*sr+y*cr
	}
	if pitch != 0 {
		cp, sp := math.Cos(pitch), math.Sin(pitch)
		y, z = y*cp-z*sp, y*sp+z*cp
	}
	if yaw != 0 {
		cy, sy := math.Cos(yaw), math.Sin(yaw)
		x, z = x*cy+z*sy, -x*sy+z*cy
	}
	return x, y, z
}

func mklnCombinedBounds(subs ...*mklnSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	found := false
	for _, sm := range subs {
		for _, p := range sm.positions {
			found = true
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}
	}
	if !found {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

func mklnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
		v[i] = math.Round(v[i]*1e6) / 1e6
	}
	return v
}
