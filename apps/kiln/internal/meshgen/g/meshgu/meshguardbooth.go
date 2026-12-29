package meshgu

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mgdbPresetMilitary   = "military"
	mgdbPresetParking    = "parking"
	mgdbPresetSentry     = "sentry"
	mgdbPresetToll       = "toll"
	mgdbPresetIndustrial = "industrial"
	mgdbPresetScifi      = "scifi"

	mgdbFinishOlive      = "olive"
	mgdbFinishWhite      = "white"
	mgdbFinishWood       = "wood"
	mgdbFinishIndustrial = "industrial"
	mgdbFinishScifi      = "scifi"

	mgdbMinScale = 0.1
	mgdbMaxScale = 10.0
)

var MeshguardboothCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshguardbooth",
	Summary: "Generate procedural guard booth, checkpoint, sentry box, tollbooth, barrier gate, and guard shack GLBs (military, parking, sentry, toll, industrial, scifi, modern, concrete-checkpoint, vintage), and one-man sentry boxes: a royal palace box, a checkpoint kiosk with a boom and a stone bartizan turret",
	Define:  mgdbDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"royal", "royal"}, {"boom-checkpoint", "military"}, {"bartizan", "stone"}},
	Command: msnbCommand,
})

type mgdbOptions struct {
	preset   string
	scale    float64
	gate     bool
	gateOpen float64
	lit      bool
	finish   string
	seed     int64
}

type mgdbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Gate      bool       `json:"gate"`
	GateOpen  float64    `json:"gateOpen"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgdbResult struct {
	clikit.Result
	mgdbReport
}

func mgdbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		gate     bool
		gateOpen float64
		lit      bool
		finish   string
		seed     int64
		asJSON   bool
		shack    mgrdsFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mgdbPresetMilitary, "guard booth `style`: military, parking, sentry, toll, industrial, scifi, modern, concrete-checkpoint, or vintage (the last three are a modern security shack, a sandbagged concrete military checkpoint and a vintage gatehouse with a sliding pass window, which take -width, -depth, -height and -open, -finish aluminum, concrete, timber, steel or weathered, and default to their own cladding); kiln gen mesh tollbooth is the full version of toll")
	fs.Float64Var(&scale, "scale", 1.0, "uniform `scale` multiplier (0.1..10.0)")
	fs.BoolVar(&gate, "gate", true, "include adjacent striped drop-arm barrier gate (defaults false for sentry unless set)")
	fs.Float64Var(&gateOpen, "gate-open", 0, "barrier arm raise `fraction` in [0, 1]: 1 raises the arm fully and turns the lane signals to open")
	fs.BoolVar(&lit, "lit", true, "enable emissive interior desk light, warning beacon, and status strips")
	fs.StringVar(&finish, "finish", "", "material `finish`: olive, white, wood, industrial, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed` for subtle procedural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	shack.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh guardbooth takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh guardbooth needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mgrdsPresets[preset]; ok {
			return mgrdsRun(a, set, mgrdsArgs{preset: preset, finish: finish, lit: lit, seed: seed, out: outPath, asJSON: asJSON, flags: shack})
		}
		if !mgdbValidPreset(preset) {
			return clikit.Usagef("-style must be military, parking, sentry, toll, industrial, scifi, modern, concrete-checkpoint, or vintage, got %q", preset)
		}
		for _, name := range mgrdsOnly {
			if set[name] {
				return clikit.Usagef("-%s does not apply to -style %s", name, preset)
			}
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mgdbMinScale || scale > mgdbMaxScale {
			return clikit.Usagef("-scale must be finite in [%.1f, %.1f], got %v", mgdbMinScale, mgdbMaxScale, scale)
		}
		if math.IsNaN(gateOpen) || math.IsInf(gateOpen, 0) || gateOpen < 0 || gateOpen > 1 {
			return clikit.Usagef("-gate-open must be in [0, 1], got %v", gateOpen)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mgdbValidFinish(finish) {
			return clikit.Usagef("-finish must be olive, white, wood, industrial, or scifi, got %q", finish)
		}

		gateExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "gate" {
				gateExplicit = true
			}
		})
		resolvedGate := gate
		if !gateExplicit && preset == mgdbPresetSentry {
			resolvedGate = false
		}

		opts := mgdbOptions{
			preset:   preset,
			scale:    scale,
			gate:     resolvedGate,
			gateOpen: gateOpen,
			lit:      lit,
			finish:   finish,
			seed:     seed,
		}

		rep, err := mgdbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgdbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshguardbooth"},
			mgdbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, gate=%t, gate-open=%g, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Gate, rep.GateOpen, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgdbValidPreset(p string) bool {
	switch p {
	case mgdbPresetMilitary, mgdbPresetParking, mgdbPresetSentry,
		mgdbPresetToll, mgdbPresetIndustrial, mgdbPresetScifi:
		return true
	default:
		return false
	}
}

func mgdbValidFinish(f string) bool {
	switch f {
	case mgdbFinishOlive, mgdbFinishWhite, mgdbFinishWood,
		mgdbFinishIndustrial, mgdbFinishScifi:
		return true
	default:
		return false
	}
}

func mgdbDefaultFinishForPreset(preset string) string {
	switch preset {
	case mgdbPresetParking, mgdbPresetToll:
		return mgdbFinishWhite
	case mgdbPresetSentry:
		return mgdbFinishWood
	case mgdbPresetIndustrial:
		return mgdbFinishIndustrial
	case mgdbPresetScifi:
		return mgdbFinishScifi
	default:
		return mgdbFinishOlive
	}
}

type mgdbPalette struct {
	cabinColor     [3]float64
	cabinRoughness float32
	cabinMetallic  float32

	glassColor     [3]float64
	glassAlpha     float32
	glassRoughness float32

	roofColor     [3]float64
	roofRoughness float32
	roofMetallic  float32

	gateRedColor   [3]float64
	gateWhiteColor [3]float64

	beaconColor    [3]float64
	beaconEmissive float32

	concreteColor     [3]float64
	concreteRoughness float32
}

func mgdbPaletteForFinish(finish, preset string, gateOpen float64) mgdbPalette {
	p := mgdbPalette{
		gateRedColor:      mgdbHexToLinear(0xcc, 0x24, 0x20),
		gateWhiteColor:    mgdbHexToLinear(0xed, 0xee, 0xeb),
		beaconColor:       mgdbHexToLinear(0xff, 0xa8, 0x1e),
		beaconEmissive:    2.6,
		concreteColor:     mgdbHexToLinear(0x8c, 0x8a, 0x82),
		concreteRoughness: 0.90,
	}

	switch finish {
	case mgdbFinishWhite:
		p.cabinColor = mgdbHexToLinear(0xe6, 0xeb, 0xf0)
		p.cabinRoughness = 0.36
		p.cabinMetallic = 0.14
		p.glassColor = mgdbHexToLinear(0x78, 0xb0, 0xcc)
		p.glassAlpha = 0.48
		p.glassRoughness = 0.08
		p.roofColor = mgdbHexToLinear(0x28, 0x52, 0x7c)
		p.roofRoughness = 0.42
		p.roofMetallic = 0.28
		p.concreteColor = mgdbHexToLinear(0xa8, 0xaa, 0xa6)
		if preset == mgdbPresetToll {
			if gateOpen >= 1 {
				p.beaconColor = mgdbHexToLinear(0x2c, 0xdc, 0x64)
			} else {
				p.beaconColor = mgdbHexToLinear(0xf2, 0x38, 0x2c)
			}
		}
	case mgdbFinishWood:
		p.cabinColor = mgdbHexToLinear(0x6e, 0x46, 0x2a)
		p.cabinRoughness = 0.68
		p.cabinMetallic = 0.02
		p.glassColor = mgdbHexToLinear(0x9a, 0xb6, 0xc2)
		p.glassAlpha = 0.45
		p.glassRoughness = 0.10
		p.roofColor = mgdbHexToLinear(0x34, 0x38, 0x3e)
		p.roofRoughness = 0.72
		p.roofMetallic = 0.06
		p.beaconColor = mgdbHexToLinear(0xff, 0xd0, 0x6e)
		p.beaconEmissive = 2.2
		p.concreteColor = mgdbHexToLinear(0xba, 0xb3, 0xa5)
	case mgdbFinishIndustrial:
		p.cabinColor = mgdbHexToLinear(0x52, 0x5d, 0x66)
		p.cabinRoughness = 0.56
		p.cabinMetallic = 0.58
		p.glassColor = mgdbHexToLinear(0x6c, 0x7c, 0x82)
		p.glassAlpha = 0.52
		p.glassRoughness = 0.14
		p.roofColor = mgdbHexToLinear(0x4c, 0x3d, 0x36)
		p.roofRoughness = 0.64
		p.roofMetallic = 0.52
		p.beaconColor = mgdbHexToLinear(0xff, 0xe0, 0x92)
		p.beaconEmissive = 2.8
		p.concreteColor = mgdbHexToLinear(0x74, 0x76, 0x74)
	case mgdbFinishScifi:
		p.cabinColor = mgdbHexToLinear(0x24, 0x2b, 0x36)
		p.cabinRoughness = 0.30
		p.cabinMetallic = 0.72
		p.glassColor = mgdbHexToLinear(0x1f, 0x6c, 0x84)
		p.glassAlpha = 0.52
		p.glassRoughness = 0.06
		p.roofColor = mgdbHexToLinear(0x18, 0x1c, 0x24)
		p.roofRoughness = 0.28
		p.roofMetallic = 0.78
		p.gateRedColor = mgdbHexToLinear(0xff, 0x3b, 0x48)
		p.gateWhiteColor = mgdbHexToLinear(0x3a, 0x42, 0x4e)
		p.beaconColor = mgdbHexToLinear(0x28, 0xe6, 0xff)
		p.beaconEmissive = 3.2
		p.concreteColor = mgdbHexToLinear(0x3a, 0x40, 0x4a)
		p.concreteRoughness = 0.62
	default: // olive
		p.cabinColor = mgdbHexToLinear(0x56, 0x61, 0x46)
		p.cabinRoughness = 0.62
		p.cabinMetallic = 0.26
		p.glassColor = mgdbHexToLinear(0x5c, 0x72, 0x6a)
		p.glassAlpha = 0.50
		p.glassRoughness = 0.10
		p.roofColor = mgdbHexToLinear(0x38, 0x3f, 0x36)
		p.roofRoughness = 0.58
		p.roofMetallic = 0.38
		p.beaconColor = mgdbHexToLinear(0xff, 0xa6, 0x1c)
		p.beaconEmissive = 2.8
		p.concreteColor = mgdbHexToLinear(0x88, 0x84, 0x78)
	}
	return p
}

type mgdbBuckets struct {
	cabin     *mgdbSubmesh
	glass     *mgdbSubmesh
	roof      *mgdbSubmesh
	gateRed   *mgdbSubmesh
	gateWhite *mgdbSubmesh
	beacon    *mgdbSubmesh
	concrete  *mgdbSubmesh
}

func mgdbBuild(opts mgdbOptions) (*scenemodel.Built, mgdbReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.preset))
	if preset == "" {
		preset = mgdbPresetMilitary
	}
	if !mgdbValidPreset(preset) {
		return nil, mgdbReport{}, fmt.Errorf("gen mesh guardbooth: unsupported style %q", opts.preset)
	}

	scale := opts.scale
	if scale == 0 {
		scale = 1.0
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mgdbMinScale || scale > mgdbMaxScale {
		return nil, mgdbReport{}, fmt.Errorf("gen mesh guardbooth: scale must be in [%.1f, %.1f], got %v", mgdbMinScale, mgdbMaxScale, opts.scale)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.finish))
	if finish == "" {
		finish = mgdbDefaultFinishForPreset(preset)
	}
	if !mgdbValidFinish(finish) {
		return nil, mgdbReport{}, fmt.Errorf("gen mesh guardbooth: unsupported finish %q", opts.finish)
	}

	b := &mgdbBuckets{
		cabin:     &mgdbSubmesh{},
		glass:     &mgdbSubmesh{},
		roof:      &mgdbSubmesh{},
		gateRed:   &mgdbSubmesh{},
		gateWhite: &mgdbSubmesh{},
		beacon:    &mgdbSubmesh{},
		concrete:  &mgdbSubmesh{},
	}
	rng := mgdbNewRNG(opts.seed)

	switch preset {
	case mgdbPresetMilitary:
		mgdbBuildMilitary(b, opts, rng)
	case mgdbPresetParking:
		mgdbBuildParking(b, opts, rng)
	case mgdbPresetSentry:
		mgdbBuildSentry(b, opts, rng)
	case mgdbPresetToll:
		mgdbBuildToll(b, opts, rng)
	case mgdbPresetIndustrial:
		mgdbBuildIndustrial(b, opts, rng)
	case mgdbPresetScifi:
		mgdbBuildScifi(b, opts, rng)
	}

	allSubs := []*mgdbSubmesh{b.cabin, b.glass, b.roof, b.gateRed, b.gateWhite, b.beacon, b.concrete}

	// Ground cleanly at Y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range allSubs {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, mgdbReport{}, errors.New("gen mesh guardbooth: generated empty mesh")
	}
	shiftY := -minY
	scaleF := float32(scale)
	shiftF := float32(shiftY)
	for _, sm := range allSubs {
		for i := range sm.positions {
			sm.positions[i].X *= scaleF
			sm.positions[i].Y = (sm.positions[i].Y + shiftF) * scaleF
			sm.positions[i].Z *= scaleF
		}
	}

	pal := mgdbPaletteForFinish(finish, preset, opts.gateOpen)
	var beaconEmissive math3d.Vec3
	if opts.lit {
		beaconEmissive = math3d.Vec3{
			X: float32(pal.beaconColor[0]) * pal.beaconEmissive,
			Y: float32(pal.beaconColor[1]) * pal.beaconEmissive,
			Z: float32(pal.beaconColor[2]) * pal.beaconEmissive,
		}
	}

	type mgdbSlot struct {
		name      string
		sub       *mgdbSubmesh
		color     [3]float64
		alpha     float32
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []mgdbSlot{
		{
			name:      "guardbooth_cabin",
			sub:       b.cabin,
			color:     pal.cabinColor,
			alpha:     1.0,
			roughness: pal.cabinRoughness,
			metallic:  pal.cabinMetallic,
		},
		{
			name:      "guardbooth_glass",
			sub:       b.glass,
			color:     pal.glassColor,
			alpha:     pal.glassAlpha,
			roughness: pal.glassRoughness,
			metallic:  0.05,
		},
		{
			name:      "guardbooth_roof",
			sub:       b.roof,
			color:     pal.roofColor,
			alpha:     1.0,
			roughness: pal.roofRoughness,
			metallic:  pal.roofMetallic,
		},
		{
			name:      "guardbooth_gate_red",
			sub:       b.gateRed,
			color:     pal.gateRedColor,
			alpha:     1.0,
			roughness: 0.34,
			metallic:  0.18,
		},
		{
			name:      "guardbooth_gate_white",
			sub:       b.gateWhite,
			color:     pal.gateWhiteColor,
			alpha:     1.0,
			roughness: 0.36,
			metallic:  0.14,
		},
		{
			name:      "guardbooth_beacon",
			sub:       b.beacon,
			color:     pal.beaconColor,
			alpha:     1.0,
			roughness: 0.14,
			metallic:  0.04,
			emissive:  beaconEmissive,
		},
		{
			name:      "guardbooth_concrete",
			sub:       b.concrete,
			color:     pal.concreteColor,
			alpha:     1.0,
			roughness: pal.concreteRoughness,
			metallic:  0.02,
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: sl.alpha,
			},
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "guardbooth_" + preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mgdbReport{}, fmt.Errorf("gen mesh guardbooth: build scene graph: %w", err)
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

	rep := mgdbReport{
		Preset:    preset,
		Finish:    finish,
		Scale:     scale,
		Gate:      opts.gate,
		GateOpen:  opts.gateOpen,
		Lit:       opts.lit,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgdbCleanVec3(bMin),
		BoundsMax: mgdbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgdbWriteGLB(outPath string, opts mgdbOptions) (mgdbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgdbReport{}, errors.New("gen mesh guardbooth: output path is required")
	}

	built, rep, err := mgdbBuild(opts)
	if err != nil {
		return mgdbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgdbReport{}, fmt.Errorf("gen mesh guardbooth: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgdbReport{}, fmt.Errorf("gen mesh guardbooth: mkdir: %w", err)
	}
	if err := mgdbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgdbReport{}, fmt.Errorf("gen mesh guardbooth: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Preset builders ---

// mgdbBuildMilitary builds an olive-drab concrete-and-steel military checkpoint guardhouse
// with wraparound horizontal windows, overhanging flat roof, roof HVAC & amber warning beacon,
// sandbag apron, and optional red/white striped drop-arm barrier gate.
func mgdbBuildMilitary(b *mgdbBuckets, opts mgdbOptions, rng *mgdbRNG) {
	padH := 0.14
	w, d := 2.20, 2.00
	waistH := 1.05
	winH := 0.92
	headerH := 0.32
	wallT := 0.12

	// Concrete foundation pad and four protective corner bollards.
	mgdbAddBox(b.concrete, mgdbVec3{0, padH * 0.5, 0}, w+0.44, padH, d+0.44)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (w*0.5 + 0.16)
			bz := sz * (d*0.5 + 0.16)
			mgdbAddCylinder(b.concrete, mgdbVec3{bx, padH, bz}, mgdbVec3{bx, padH + 0.72, bz}, 0.085, 0.080, 10, true, true)
			mgdbAddCylinder(b.gateRed, mgdbVec3{bx, padH + 0.58, bz}, mgdbVec3{bx, padH + 0.68, bz}, 0.084, 0.083, 10, false, false)
		}
	}

	y0 := padH
	// Floor slab.
	mgdbAddBox(b.concrete, mgdbVec3{0, y0 + 0.03, 0}, w-0.06, 0.06, d-0.06)

	// Lower armored waist walls (4 sides).
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + waistH*0.5, d*0.5 - wallT*0.5}, w, waistH, wallT)
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + waistH*0.5, -d*0.5 + wallT*0.5}, w, waistH, wallT)
	mgdbAddBox(b.cabin, mgdbVec3{-w*0.5 + wallT*0.5, y0 + waistH*0.5, 0}, wallT, waistH, d-wallT*2)
	mgdbAddBox(b.cabin, mgdbVec3{w*0.5 - wallT*0.5, y0 + waistH*0.5, 0}, wallT, waistH, d-wallT*2)

	// Exterior reinforced armor ribs along waist.
	for _, x := range []float64{-0.75, 0.0, 0.75} {
		mgdbAddBox(b.roof, mgdbVec3{x, y0 + waistH*0.5, d*0.5 + 0.015}, 0.06, waistH-0.08, 0.03)
	}

	// Solid rear upper wall with steel access door and handle.
	upperH := winH + headerH
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + waistH + upperH*0.5, -d*0.5 + wallT*0.5}, w, upperH, wallT)
	mgdbAddBox(b.roof, mgdbVec3{0, y0 + 1.02, -d*0.5 - 0.02}, 0.86, 1.96, 0.04)
	mgdbAddBox(b.gateWhite, mgdbVec3{0.32, y0 + 1.02, -d*0.5 - 0.055}, 0.04, 0.16, 0.04)

	// Four corner structural posts + window mullions.
	postY := y0 + waistH + winH*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgdbAddBox(b.cabin, mgdbVec3{sx * (w*0.5 - 0.08), postY, sz * (d*0.5 - 0.08)}, 0.16, winH, 0.16)
		}
	}
	// Front and side window mullions + sills.
	mgdbAddBox(b.roof, mgdbVec3{0, y0 + waistH + 0.025, d*0.5 + 0.02}, w+0.06, 0.05, 0.18)
	mgdbAddBox(b.cabin, mgdbVec3{0, postY, d*0.5 - 0.05}, 0.05, winH, 0.06)
	mgdbAddBox(b.cabin, mgdbVec3{w*0.5 - 0.05, postY, 0}, 0.06, winH, 0.05)
	mgdbAddBox(b.cabin, mgdbVec3{-w*0.5 + 0.05, postY, 0}, 0.06, winH, 0.05)

	// Wraparound horizontal glass windows (front, left, right).
	mgdbAddBox(b.glass, mgdbVec3{0, postY, d*0.5 - 0.05}, w-0.30, winH-0.06, 0.03)
	mgdbAddBox(b.glass, mgdbVec3{w*0.5 - 0.05, postY, 0}, 0.03, winH-0.06, d-0.30)
	mgdbAddBox(b.glass, mgdbVec3{-w*0.5 + 0.05, postY, 0}, 0.03, winH-0.06, d-0.30)

	// Upper header band above windows.
	headerY := y0 + waistH + winH + headerH*0.5
	mgdbAddBox(b.cabin, mgdbVec3{0, headerY, d*0.5 - wallT*0.5}, w, headerH, wallT)
	mgdbAddBox(b.cabin, mgdbVec3{w*0.5 - wallT*0.5, headerY, 0}, wallT, headerH, d-wallT*2)
	mgdbAddBox(b.cabin, mgdbVec3{-w*0.5 + wallT*0.5, headerY, 0}, wallT, headerH, d-wallT*2)

	// Interior guard desk, radio box, and warm interior lamp.
	deskY := y0 + 0.86
	mgdbAddBox(b.cabin, mgdbVec3{0, deskY, d*0.5 - 0.38}, w-0.34, 0.06, 0.50)
	mgdbAddBox(b.roof, mgdbVec3{-0.55, deskY + 0.14, d*0.5 - 0.34}, 0.36, 0.22, 0.24)
	lampY := y0 + waistH + winH + headerH - 0.08
	mgdbAddBox(b.roof, mgdbVec3{0, lampY + 0.03, 0.15}, 0.60, 0.04, 0.14)
	mgdbAddBox(b.beacon, mgdbVec3{0, lampY - 0.01, 0.15}, 0.54, 0.04, 0.10)

	// Overhanging flat roof with fascia lip.
	roofBaseY := y0 + waistH + upperH
	roofH := 0.20
	mgdbAddBox(b.roof, mgdbVec3{0, roofBaseY + roofH*0.5, 0.08}, w+0.72, roofH, d+0.78)
	mgdbAddBox(b.cabin, mgdbVec3{0, roofBaseY + roofH + 0.03, 0.08}, w+0.64, 0.06, d+0.70)

	// Roof-mounted HVAC unit with louvered vent slats.
	hvacX := -0.45 + (rng.float64()-0.5)*0.08
	hvacZ := -0.25 + (rng.float64()-0.5)*0.08
	hvacY := roofBaseY + roofH + 0.06
	mgdbAddBox(b.roof, mgdbVec3{hvacX, hvacY + 0.22, hvacZ}, 0.78, 0.44, 0.62)
	for i := 0; i < 4; i++ {
		ly := hvacY + 0.10 + float64(i)*0.08
		mgdbAddBox(b.cabin, mgdbVec3{hvacX, ly, hvacZ + 0.32}, 0.62, 0.025, 0.03)
	}

	// Roof amber rotating warning beacon on pedestal.
	beaconX := 0.62
	beaconZ := 0.48
	beaconY := roofBaseY + roofH + 0.06
	mgdbAddCylinder(b.roof, mgdbVec3{beaconX, beaconY, beaconZ}, mgdbVec3{beaconX, beaconY + 0.14, beaconZ}, 0.10, 0.085, 12, true, true)
	mgdbAddCylinder(b.beacon, mgdbVec3{beaconX, beaconY + 0.14, beaconZ}, mgdbVec3{beaconX, beaconY + 0.30, beaconZ}, 0.080, 0.075, 12, true, false)
	mgdbAddDome(b.beacon, mgdbVec3{beaconX, beaconY + 0.30, beaconZ}, 0.075, 0.075, 0.075, 12, 6)

	// Sandbag apron stacked along front and front-left perimeter.
	for row := 0; row < 3; row++ {
		sy := 0.09 + float64(row)*0.165
		count := 5 - row/2
		for i := 0; i < count; i++ {
			t := float64(i) - float64(count-1)*0.5
			sx := t*0.44 + (rng.float64()-0.5)*0.03
			sz := d*0.5 + 0.44 + float64(row)*(-0.02) + (rng.float64()-0.5)*0.03
			yaw := (rng.float64() - 0.5) * 0.14
			mgdbAddSandbag(b.concrete, mgdbVec3{sx, sy, sz}, 0.42, 0.17, 0.24, yaw)
		}
	}

	// Optional striped red/white drop-arm barrier gate on the +X lane side.
	if opts.gate {
		mgdbAddBarrierGate(b, w*0.5+0.68, 0.35, 0, 3.20, opts.gateOpen, opts.lit, false)
	}
}

// mgdbBuildParking builds a modern white/blue glass-walled parking-garage attendant kiosk
// on a rounded concrete curb island with sliding ticket window and automated barrier arm.
func mgdbBuildParking(b *mgdbBuckets, opts mgdbOptions, rng *mgdbRNG) {
	islandH := 0.18
	w, d := 1.72, 2.56
	kickH := 0.78
	winH := 1.38
	headerH := 0.26

	// Rounded concrete curb island with bullnose ends.
	mgdbAddBox(b.concrete, mgdbVec3{0, islandH * 0.5, 0}, w+0.46, islandH, d+0.36)
	mgdbAddCylinder(b.concrete, mgdbVec3{0, 0, d*0.5 + 0.18}, mgdbVec3{0, islandH, d*0.5 + 0.18}, (w+0.46)*0.5, (w+0.46)*0.5, 16, true, true)
	mgdbAddCylinder(b.concrete, mgdbVec3{0, 0, -d*0.5 - 0.18}, mgdbVec3{0, islandH, -d*0.5 - 0.18}, (w+0.46)*0.5, (w+0.46)*0.5, 16, true, true)

	y0 := islandH
	// Crisp lower painted kick-panel enclosure.
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + kickH*0.5, 0}, w, kickH, d)

	// Slim aluminum/painted corner columns and horizontal window sills.
	postY := y0 + kickH + winH*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgdbAddBox(b.cabin, mgdbVec3{sx * (w*0.5 - 0.06), postY, sz * (d*0.5 - 0.06)}, 0.12, winH, 0.12)
		}
	}
	// Wraparound curtain glass on all four sides.
	mgdbAddBox(b.glass, mgdbVec3{0, postY, d*0.5 - 0.04}, w-0.22, winH-0.06, 0.03)
	mgdbAddBox(b.glass, mgdbVec3{0, postY, -d*0.5 + 0.04}, w-0.22, winH-0.06, 0.03)
	mgdbAddBox(b.glass, mgdbVec3{-w*0.5 + 0.04, postY, 0}, 0.03, winH-0.06, d-0.22)
	// Right side (+X) has a recessed sliding ticket window with outer counter tray.
	mgdbAddBox(b.glass, mgdbVec3{w*0.5 - 0.04, postY, -0.58}, 0.03, winH-0.06, d*0.5-0.18)
	mgdbAddBox(b.glass, mgdbVec3{w*0.5 - 0.07, postY, 0.44}, 0.03, winH-0.10, 0.72)
	mgdbAddBox(b.roof, mgdbVec3{w*0.5 + 0.08, y0 + kickH + 0.03, 0.42}, 0.24, 0.05, 0.88)
	mgdbAddBox(b.cabin, mgdbVec3{w*0.5 - 0.04, postY, 0.0}, 0.06, winH, 0.06)

	// Interior attendant counter, monitor, and ceiling light panel.
	mgdbAddBox(b.cabin, mgdbVec3{0.25, y0 + 0.84, 0.15}, 0.62, 0.06, 1.45)
	mgdbAddBox(b.roof, mgdbVec3{0.35, y0 + 1.06, 0.42}, 0.22, 0.30, 0.34)
	mgdbAddBox(b.beacon, mgdbVec3{0, y0 + kickH + winH + 0.02, 0}, 0.72, 0.04, 1.20)

	// Upper header fascia & overhanging modern flat canopy roof.
	headerY := y0 + kickH + winH + headerH*0.5
	mgdbAddBox(b.roof, mgdbVec3{0, headerY, 0}, w+0.44, headerH, d+0.48)
	mgdbAddBox(b.gateWhite, mgdbVec3{0, headerY + headerH*0.5 + 0.03, 0}, w+0.36, 0.06, d+0.40)

	// Compact roof AC box & parking status sign bar.
	acOffset := (rng.float64() - 0.5) * 0.10
	mgdbAddBox(b.cabin, mgdbVec3{0, headerY + headerH*0.5 + 0.20, -0.35 + acOffset}, 0.72, 0.28, 0.64)
	mgdbAddBox(b.beacon, mgdbVec3{w*0.5 + 0.23, headerY, 0}, 0.03, 0.12, 1.30)

	if opts.gate {
		mgdbAddBarrierGate(b, w*0.5+0.64, 0.65, 0, 3.00, opts.gateOpen, opts.lit, false)
	}
}

// mgdbBuildSentry builds a classic European royal palace tall wooden single-guard sentry box
// with arched front doorway, paneled timber walls, and steep pyramidal shingle roof.
func mgdbBuildSentry(b *mgdbBuckets, opts mgdbOptions, rng *mgdbRNG) {
	plinthH := 0.14
	w, d := 1.18, 1.16
	wallH := 2.12
	wallT := 0.09

	// Raised palace stone plinth step.
	mgdbAddBox(b.concrete, mgdbVec3{0, plinthH * 0.5, 0.06}, w+0.26, plinthH, d+0.34)
	y0 := plinthH

	// Solid wooden back, left, and right walls.
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + wallH*0.5, -d*0.5 + wallT*0.5}, w, wallH, wallT)
	mgdbAddBox(b.cabin, mgdbVec3{-w*0.5 + wallT*0.5, y0 + wallH*0.5, 0}, wallT, wallH, d)
	mgdbAddBox(b.cabin, mgdbVec3{w*0.5 - wallT*0.5, y0 + wallH*0.5, 0}, wallT, wallH, d)

	// Vertical tongue-and-groove timber battens on side walls.
	for _, sx := range []float64{-1, 1} {
		for i := -2; i <= 2; i++ {
			bz := float64(i) * 0.22
			mgdbAddBox(b.cabin, mgdbVec3{sx * (w*0.5 + 0.012), y0 + wallH*0.5, bz}, 0.025, wallH-0.08, 0.04)
		}
		// Small side observation peek-window.
		mgdbAddBox(b.roof, mgdbVec3{sx * (w*0.5 + 0.015), y0 + 1.50, 0}, 0.04, 0.38, 0.28)
		mgdbAddBox(b.glass, mgdbVec3{sx * (w*0.5 + 0.025), y0 + 1.50, 0}, 0.02, 0.30, 0.20)
	}

	// Front arched doorway framing: two side pilasters + semicircular arch header + keystone.
	doorW := 0.78
	pillarW := (w - doorW) * 0.5
	archSpringY := y0 + 1.62
	mgdbAddBox(b.cabin, mgdbVec3{-w*0.5 + pillarW*0.5, y0 + (archSpringY-y0)*0.5, d*0.5 - wallT*0.5}, pillarW, archSpringY-y0, wallT+0.03)
	mgdbAddBox(b.cabin, mgdbVec3{w*0.5 - pillarW*0.5, y0 + (archSpringY-y0)*0.5, d*0.5 - wallT*0.5}, pillarW, archSpringY-y0, wallT+0.03)
	// Arch spandrel top bar.
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + wallH - 0.11, d*0.5 - wallT*0.5}, w, 0.22, wallT+0.02)
	// Semicircular wooden arch ring.
	mgdbAddArch(b.cabin, mgdbVec3{0, archSpringY, d*0.5 - wallT*0.5}, doorW*0.5, wallT+0.05, 0.11, 14)
	// Decorative keystone & royal coat-of-arms crest plaque above arch.
	mgdbAddBox(b.gateWhite, mgdbVec3{0, archSpringY + doorW*0.5 + 0.06, d*0.5 + 0.03}, 0.14, 0.16, 0.05)

	// Interior wooden floor & warm wall-mounted guard lantern.
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + 0.03, 0}, w-0.16, 0.06, d-0.16)
	lanternY := y0 + wallH - 0.26
	mgdbAddBox(b.roof, mgdbVec3{0, lanternY + 0.08, -d*0.5 + 0.18}, 0.14, 0.06, 0.14)
	mgdbAddCylinder(b.beacon, mgdbVec3{0, lanternY - 0.06, -d*0.5 + 0.18}, mgdbVec3{0, lanternY + 0.06, -d*0.5 + 0.18}, 0.055, 0.065, 10, true, true)

	// Decorative cornice molding under roof.
	eaveY := y0 + wallH
	mgdbAddBox(b.cabin, mgdbVec3{0, eaveY + 0.05, 0}, w+0.18, 0.10, d+0.18)

	// Steep overhanging pyramidal shingle roof with stepped shingle tiers + turned finial.
	roofBaseW := w + 0.42
	roofBaseD := d + 0.42
	roofH := 0.86 + (rng.float64()-0.5)*0.04
	mgdbAddBox(b.roof, mgdbVec3{0, eaveY + 0.13, 0}, roofBaseW, 0.07, roofBaseD)
	mgdbAddPyramid(b.roof, mgdbVec3{0, eaveY + 0.16, 0}, roofBaseW, roofBaseD, roofH)
	// Stepped decorative shingle bands.
	for i := 1; i <= 3; i++ {
		frac := float64(i) * 0.24
		ty := eaveY + 0.16 + roofH*frac
		tw := roofBaseW*(1.0-frac) + 0.03
		td := roofBaseD*(1.0-frac) + 0.03
		mgdbAddBox(b.roof, mgdbVec3{0, ty, 0}, tw, 0.03, td)
	}
	// Spire finial at apex.
	apexY := eaveY + 0.16 + roofH
	mgdbAddCylinder(b.gateWhite, mgdbVec3{0, apexY - 0.02, 0}, mgdbVec3{0, apexY + 0.22, 0}, 0.045, 0.012, 10, true, true)
	mgdbAddDome(b.gateWhite, mgdbVec3{0, apexY + 0.10, 0}, 0.055, 0.055, 0.055, 10, 6)

	if opts.gate {
		mgdbAddBarrierGate(b, w*0.5+0.78, 0.15, 0, 2.80, opts.gateOpen, opts.lit, false)
	}
}

// mgdbBuildToll builds a highway expressway concrete-bumpered tollbooth with overhanging
// fascia canopy, green/red lane signal arrow, and driver-side toll basket.
func mgdbBuildToll(b *mgdbBuckets, opts mgdbOptions, rng *mgdbRNG) {
	islandH := 0.24
	w, d := 1.56, 3.10
	waistH := 1.02
	winH := 1.10

	// Elongated concrete island with heavy crash-attenuator bullnose bumpers.
	mgdbAddBox(b.concrete, mgdbVec3{0, islandH * 0.5, 0}, w+0.42, islandH, d+0.70)
	for _, sz := range []float64{-1, 1} {
		bz := sz * (d*0.5 + 0.52)
		mgdbAddCylinder(b.concrete, mgdbVec3{0, 0, bz}, mgdbVec3{0, 0.84, bz}, 0.58, 0.44, 14, true, true)
		mgdbAddCylinder(b.gateRed, mgdbVec3{0, 0.54, bz}, mgdbVec3{0, 0.68, bz}, 0.50, 0.48, 14, false, false)
		mgdbAddCylinder(b.gateWhite, mgdbVec3{0, 0.38, bz}, mgdbVec3{0, 0.54, bz}, 0.53, 0.50, 14, false, false)
	}

	y0 := islandH
	// Lower aerodynamic tollbooth cabin.
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + waistH*0.5, 0}, w, waistH, d)

	// Corner mullions and panoramic wraparound windows.
	postY := y0 + waistH + winH*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgdbAddBox(b.cabin, mgdbVec3{sx * (w*0.5 - 0.06), postY, sz * (d*0.5 - 0.06)}, 0.12, winH, 0.12)
		}
		mgdbAddBox(b.cabin, mgdbVec3{sx * (w*0.5 - 0.05), postY, 0}, 0.08, winH, 0.08)
	}
	mgdbAddBox(b.glass, mgdbVec3{0, postY, d*0.5 - 0.04}, w-0.22, winH-0.06, 0.03)
	mgdbAddBox(b.glass, mgdbVec3{0, postY, -d*0.5 + 0.04}, w-0.22, winH-0.06, 0.03)
	mgdbAddBox(b.glass, mgdbVec3{w*0.5 - 0.04, postY, 0}, 0.03, winH-0.06, d-0.22)
	mgdbAddBox(b.glass, mgdbVec3{-w*0.5 + 0.04, postY, 0}, 0.03, winH-0.06, d-0.22)

	// Interior toll counter & warm overhead lamp.
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + 0.92, 0.35}, w-0.30, 0.06, 1.30)
	mgdbAddBox(b.beacon, mgdbVec3{0, y0 + waistH + winH - 0.04, 0}, 0.48, 0.04, 1.25)

	// Driver-side exact-change toll basket funnel on +X side.
	basketX := w*0.5 + 0.24
	basketZ := 0.55 + (rng.float64()-0.5)*0.06
	mgdbAddBox(b.roof, mgdbVec3{basketX - 0.10, y0 + 0.65, basketZ}, 0.24, 0.52, 0.26)
	mgdbAddCylinder(b.gateRed, mgdbVec3{basketX + 0.02, y0 + 0.88, basketZ}, mgdbVec3{basketX + 0.14, y0 + 1.18, basketZ}, 0.11, 0.24, 12, true, true)

	// Tall wide overhanging highway fascia canopy supported by steel columns.
	canopyY := y0 + waistH + winH + 0.72
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (w*0.5 - 0.10)
			cz := sz * (d*0.5 - 0.16)
			mgdbAddBox(b.roof, mgdbVec3{cx, y0 + waistH + winH + 0.36, cz}, 0.14, 0.74, 0.14)
		}
	}
	mgdbAddBox(b.roof, mgdbVec3{0.55, canopyY + 0.22, 0}, w+2.40, 0.44, d+0.90)
	mgdbAddBox(b.gateWhite, mgdbVec3{0.55, canopyY + 0.04, d*0.5 + 0.46}, w+2.36, 0.10, 0.04)

	// Overhead lane signal box on the front fascia (+Z) showing green arrow or red stop bar.
	sigX := w*0.5 + 0.95
	sigY := canopyY + 0.22
	sigZ := d*0.5 + 0.48
	mgdbAddBox(b.roof, mgdbVec3{sigX, sigY, sigZ}, 0.58, 0.46, 0.10)
	if opts.gateOpen >= 1 {
		// Glowing green downward lane-open arrow.
		mgdbAddBox(b.beacon, mgdbVec3{sigX, sigY + 0.06, sigZ + 0.06}, 0.10, 0.22, 0.04)
		mgdbAddBoxRotZ(b.beacon, mgdbVec3{sigX, sigY - 0.08, sigZ + 0.06}, mgdbVec3{-0.07, 0.04, 0}, 0.18, 0.07, 0.04, -0.78)
		mgdbAddBoxRotZ(b.beacon, mgdbVec3{sigX, sigY - 0.08, sigZ + 0.06}, mgdbVec3{0.07, 0.04, 0}, 0.18, 0.07, 0.04, 0.78)
	} else {
		// Glowing red X / stop cross.
		mgdbAddBoxRotZ(b.beacon, mgdbVec3{sigX, sigY, sigZ + 0.06}, mgdbVec3{0, 0, 0}, 0.34, 0.07, 0.04, 0.78)
		mgdbAddBoxRotZ(b.beacon, mgdbVec3{sigX, sigY, sigZ + 0.06}, mgdbVec3{0, 0, 0}, 0.34, 0.07, 0.04, -0.78)
	}

	if opts.gate {
		mgdbAddBarrierGate(b, w*0.5+0.52, -0.45, 0, 3.10, opts.gateOpen, opts.lit, false)
	}
}

// mgdbBuildIndustrial builds a corrugated steel factory/dockyard gatekeeper shack
// with floodlight mast, work desk, and exterior clipboard pass-through window.
func mgdbBuildIndustrial(b *mgdbBuckets, opts mgdbOptions, rng *mgdbRNG) {
	padH := 0.12
	w, d := 2.30, 2.08
	waistH := 1.04
	winH := 0.94
	headerH := 0.28
	wallT := 0.10

	// Concrete slab with corner bumper bollards.
	mgdbAddBox(b.concrete, mgdbVec3{0, padH * 0.5, 0}, w+0.36, padH, d+0.36)
	for _, sx := range []float64{-1, 1} {
		mgdbAddCylinder(b.gateRed, mgdbVec3{sx * (w*0.5 + 0.14), padH, d*0.5 + 0.14}, mgdbVec3{sx * (w*0.5 + 0.14), padH + 0.76, d*0.5 + 0.14}, 0.07, 0.07, 10, true, true)
	}

	y0 := padH
	// Lower corrugated steel walls.
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + waistH*0.5, d*0.5 - wallT*0.5}, w, waistH, wallT)
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + waistH*0.5, -d*0.5 + wallT*0.5}, w, waistH, wallT)
	mgdbAddBox(b.cabin, mgdbVec3{-w*0.5 + wallT*0.5, y0 + waistH*0.5, 0}, wallT, waistH, d-wallT*2)
	mgdbAddBox(b.cabin, mgdbVec3{w*0.5 - wallT*0.5, y0 + waistH*0.5, 0}, wallT, waistH, d-wallT*2)

	// Corrugated vertical steel ribs along front, back, and sides.
	for x := -w*0.5 + 0.14; x <= w*0.5-0.14; x += 0.18 {
		mgdbAddBox(b.cabin, mgdbVec3{x, y0 + waistH*0.5, d*0.5 + 0.015}, 0.045, waistH-0.06, 0.03)
		mgdbAddBox(b.cabin, mgdbVec3{x, y0 + (waistH+winH+headerH)*0.5, -d*0.5 - 0.015}, 0.045, waistH+winH+headerH-0.08, 0.03)
	}
	for z := -d*0.5 + 0.16; z <= d*0.5-0.16; z += 0.18 {
		mgdbAddBox(b.cabin, mgdbVec3{-w*0.5 - 0.015, y0 + waistH*0.5, z}, 0.03, waistH-0.06, 0.045)
		mgdbAddBox(b.cabin, mgdbVec3{w*0.5 + 0.015, y0 + waistH*0.5, z}, 0.03, waistH-0.06, 0.045)
	}

	// Solid rear upper wall.
	upperH := winH + headerH
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + waistH + upperH*0.5, -d*0.5 + wallT*0.5}, w, upperH, wallT)

	// Steel window frames + corner posts.
	postY := y0 + waistH + winH*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgdbAddBox(b.roof, mgdbVec3{sx * (w*0.5 - 0.06), postY, sz * (d*0.5 - 0.06)}, 0.12, winH, 0.12)
		}
	}
	mgdbAddBox(b.glass, mgdbVec3{0, postY, d*0.5 - 0.04}, w-0.26, winH-0.06, 0.03)
	mgdbAddBox(b.glass, mgdbVec3{w*0.5 - 0.04, postY, 0}, 0.03, winH-0.06, d-0.26)
	mgdbAddBox(b.glass, mgdbVec3{-w*0.5 + 0.04, postY, 0}, 0.03, winH-0.06, d-0.26)

	// Exterior clipboard pass-through ledge + clipboard prop on front window.
	mgdbAddBox(b.roof, mgdbVec3{0, y0 + waistH + 0.03, d*0.5 + 0.12}, 1.05, 0.05, 0.28)
	mgdbAddBoxRotY(b.gateWhite, mgdbVec3{0.18, y0 + waistH + 0.068, d*0.5 + 0.13}, 0.22, 0.025, 0.30, 0.18+(rng.float64()-0.5)*0.12)

	// Interior work desk & overhead industrial cage bulb.
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + 0.88, d*0.5 - 0.36}, w-0.30, 0.06, 0.52)
	mgdbAddBox(b.roof, mgdbVec3{0, y0 + waistH + upperH - 0.06, 0}, 0.45, 0.05, 0.14)
	mgdbAddBox(b.beacon, mgdbVec3{0, y0 + waistH + upperH - 0.10, 0}, 0.40, 0.04, 0.10)

	// Upper header band.
	headerY := y0 + waistH + winH + headerH*0.5
	mgdbAddBox(b.cabin, mgdbVec3{0, headerY, d*0.5 - wallT*0.5}, w, headerH, wallT)
	mgdbAddBox(b.cabin, mgdbVec3{w*0.5 - wallT*0.5, headerY, 0}, wallT, headerH, d-wallT*2)
	mgdbAddBox(b.cabin, mgdbVec3{-w*0.5 + wallT*0.5, headerY, 0}, wallT, headerH, d-wallT*2)

	// Sloped corrugated shed roof overhanging toward the front (+Z).
	roofBaseY := y0 + waistH + upperH + 0.06
	mgdbAddBoxRotX(b.roof, mgdbVec3{0, roofBaseY, 0.10}, mgdbVec3{0, 0, 0}, w+0.68, 0.12, d+0.82, 0.09)

	// Roof exhaust vent pipe.
	mgdbAddCylinder(b.roof, mgdbVec3{-0.65, roofBaseY + 0.06, -0.55}, mgdbVec3{-0.65, roofBaseY + 0.62, -0.55}, 0.07, 0.07, 10, true, true)
	mgdbAddCylinder(b.roof, mgdbVec3{-0.65, roofBaseY + 0.62, -0.55}, mgdbVec3{-0.65, roofBaseY + 0.70, -0.55}, 0.13, 0.04, 10, true, true)

	// Mast-mounted industrial floodlight above the front-right corner.
	mastX, mastZ := w*0.5-0.15, d*0.5-0.15
	mgdbAddCylinder(b.roof, mgdbVec3{mastX, roofBaseY + 0.02, mastZ}, mgdbVec3{mastX, roofBaseY + 0.92, mastZ}, 0.032, 0.028, 8, true, true)
	mgdbAddBoxRotX(b.roof, mgdbVec3{mastX, roofBaseY + 0.92, mastZ + 0.08}, mgdbVec3{0, 0, 0}, 0.36, 0.22, 0.14, 0.32)
	mgdbAddBoxRotX(b.beacon, mgdbVec3{mastX, roofBaseY + 0.92, mastZ + 0.08}, mgdbVec3{0, 0, 0.08}, 0.30, 0.16, 0.03, 0.32)

	if opts.gate {
		mgdbAddBarrierGate(b, w*0.5+0.72, 0.28, 0, 3.30, opts.gateOpen, opts.lit, false)
	}
}

// mgdbBuildScifi builds a sleek armored angular corporate/cyberpunk security checkpoint pod
// with holographic scanner arch, angled visor glass, and glowing status strips.
func mgdbBuildScifi(b *mgdbBuckets, opts mgdbOptions, rng *mgdbRNG) {
	deckH := 0.16
	w, d := 2.10, 2.04
	waistH := 1.02
	winH := 0.96

	// Chamfered armored foundation deck.
	mgdbAddBox(b.concrete, mgdbVec3{0, deckH * 0.5, 0}, w+0.52, deckH, d+0.52)
	for _, sx := range []float64{-1, 1} {
		mgdbAddBox(b.roof, mgdbVec3{sx * (w*0.5 + 0.24), deckH + 0.04, 0}, 0.06, 0.08, d+0.36)
	}

	y0 := deckH
	// Lower beveled/armored hull with cantilevered side ribs.
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + waistH*0.5, 0}, w, waistH, d)
	for _, sx := range []float64{-1, 1} {
		mgdbAddBoxRotZ(b.roof, mgdbVec3{sx * (w*0.5 + 0.05), y0 + waistH*0.5, 0}, mgdbVec3{0, 0, 0}, 0.10, waistH*0.92, d*0.82, sx*0.14)
	}

	// Angled corner armor pylons + glowing vertical status strips.
	postY := y0 + waistH + winH*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (w*0.5 - 0.04)
			pz := sz * (d*0.5 - 0.04)
			mgdbAddBoxRotY(b.cabin, mgdbVec3{px, postY, pz}, 0.22, winH+0.12, 0.22, 0.785)
			mgdbAddBoxRotY(b.beacon, mgdbVec3{px + sx*0.09, postY, pz + sz*0.09}, 0.04, winH-0.06, 0.04, 0.785)
		}
	}

	// Wraparound dark-tinted visor glass + interior holo console.
	mgdbAddBox(b.glass, mgdbVec3{0, postY, d*0.5 - 0.04}, w-0.30, winH-0.06, 0.04)
	mgdbAddBox(b.glass, mgdbVec3{0, postY, -d*0.5 + 0.04}, w-0.30, winH-0.06, 0.04)
	mgdbAddBox(b.glass, mgdbVec3{w*0.5 - 0.04, postY, 0}, 0.04, winH-0.06, d-0.30)
	mgdbAddBox(b.glass, mgdbVec3{-w*0.5 + 0.04, postY, 0}, 0.04, winH-0.06, d-0.30)
	mgdbAddBox(b.cabin, mgdbVec3{0, y0 + 0.90, 0.28}, w-0.46, 0.08, 0.56)
	mgdbAddBox(b.beacon, mgdbVec3{0, y0 + 1.08, 0.34}, 0.68, 0.22, 0.03)

	// Angular overhanging wing canopy roof with dual dorsal sensor fins & perimeter light strip.
	roofY := y0 + waistH + winH + 0.14
	mgdbAddBox(b.roof, mgdbVec3{0, roofY, 0.10}, w+0.86, 0.24, d+0.92)
	mgdbAddBox(b.cabin, mgdbVec3{0, roofY + 0.18, -0.05}, w+0.20, 0.14, d+0.24)
	mgdbAddBox(b.beacon, mgdbVec3{0, roofY - 0.02, d*0.5 + 0.57}, w+0.78, 0.045, 0.03)
	for _, sx := range []float64{-1, 1} {
		finZ := -0.35 + (rng.float64()-0.5)*0.08
		mgdbAddBoxRotX(b.roof, mgdbVec3{sx * 0.58, roofY + 0.42, finZ}, mgdbVec3{0, 0, 0}, 0.08, 0.36, 0.72, -0.26)
	}

	// Holographic security scanner arch flanking the +X checkpoint lane.
	archCenterX := w*0.5 + 1.65
	archHalfW := 1.15
	archSpringY := 2.05
	// Twin armored scanner pylons.
	for _, sx := range []float64{-1, 1} {
		px := archCenterX + sx*archHalfW
		mgdbAddBox(b.concrete, mgdbVec3{px, 0.07, 0}, 0.44, 0.14, 0.58)
		mgdbAddBox(b.cabin, mgdbVec3{px, archSpringY*0.5 + 0.07, 0}, 0.28, archSpringY-0.07, 0.38)
		mgdbAddBox(b.beacon, mgdbVec3{px - sx*0.15, archSpringY*0.5 + 0.12, 0}, 0.03, archSpringY-0.28, 0.12)
	}
	// Overhead scanner arch beam + holographic scan curtain strip.
	mgdbAddArch(b.roof, mgdbVec3{archCenterX, archSpringY, 0}, archHalfW, 0.34, 0.16, 16)
	mgdbAddArch(b.beacon, mgdbVec3{archCenterX, archSpringY, 0}, archHalfW-0.14, 0.06, 0.04, 16)
	if opts.gateOpen < 1 {
		// Translucent holographic scan barrier field when checkpoint is closed.
		mgdbAddBox(b.glass, mgdbVec3{archCenterX, 1.15, 0}, archHalfW*2-0.34, 1.85, 0.025)
	}

	if opts.gate {
		mgdbAddBarrierGate(b, w*0.5+0.52, 0.85, 0, 2.75, opts.gateOpen, opts.lit, true)
	}
}

// mgdbAddBarrierGate builds an adjacent motorized drop-arm barrier pedestal and alternating
// red/white striped boom arm extending along +X, raised when open is true.
func mgdbAddBarrierGate(b *mgdbBuckets, baseX, baseZ, baseY, armLen, open float64, lit, scifi bool) {
	// Concrete footing pad.
	mgdbAddBox(b.concrete, mgdbVec3{baseX, baseY + 0.06, baseZ}, 0.56, 0.12, 0.56)

	// Motor pedestal cabinet.
	pedH := 1.04
	pedY := baseY + 0.12 + pedH*0.5
	mgdbAddBox(b.gateWhite, mgdbVec3{baseX, pedY, baseZ}, 0.36, pedH, 0.34)
	mgdbAddBox(b.gateRed, mgdbVec3{baseX, baseY + 0.12 + pedH + 0.045, baseZ}, 0.39, 0.09, 0.37)
	// Front access service panel.
	mgdbAddBox(b.roof, mgdbVec3{baseX, pedY - 0.06, baseZ + 0.18}, 0.24, 0.58, 0.025)

	// Status LED beacon on top of pedestal.
	if lit || scifi {
		mgdbAddCylinder(b.beacon, mgdbVec3{baseX, baseY + 0.12 + pedH + 0.09, baseZ}, mgdbVec3{baseX, baseY + 0.12 + pedH + 0.19, baseZ}, 0.055, 0.050, 10, true, true)
	}

	// Pivot axle and mounting bracket.
	pivot := mgdbVec3{baseX, baseY + 0.12 + pedH - 0.16, baseZ + 0.22}
	mgdbAddCylinder(b.roof, mgdbVec3{pivot.x, pivot.y, baseZ + 0.15}, mgdbVec3{pivot.x, pivot.y, pivot.z + 0.08}, 0.065, 0.065, 12, true, true)

	angle := 0.0
	if open > 0 {
		angle = 72.0 * math.Pi / 180.0 * open
	}

	// Counterweight tail on -X side of pivot.
	mgdbAddBoxRotZ(b.roof, pivot, mgdbVec3{-0.26, 0, 0}, 0.42, 0.12, 0.08, angle)

	// Alternating red & white striped barrier boom arm segments along +X.
	stripes := 8
	segLen := armLen / float64(stripes)
	for i := 0; i < stripes; i++ {
		cx := 0.06 + (float64(i)+0.5)*segLen
		target := b.gateRed
		if i%2 == 1 {
			target = b.gateWhite
		}
		mgdbAddBoxRotZ(target, pivot, mgdbVec3{cx, 0, 0}, segLen+0.002, 0.085, 0.045, angle)
	}

	// Far-end rest post when arm is lowered (grounded on Y=0).
	restX := baseX + armLen - 0.18
	mgdbAddBox(b.concrete, mgdbVec3{restX, baseY + 0.05, pivot.z}, 0.24, 0.10, 0.24)
	mgdbAddCylinder(b.roof, mgdbVec3{restX, baseY + 0.10, pivot.z}, mgdbVec3{restX, pivot.y - 0.05, pivot.z}, 0.032, 0.030, 8, true, true)
	mgdbAddBox(b.gateRed, mgdbVec3{restX, pivot.y - 0.05, pivot.z}, 0.12, 0.06, 0.09)
}

// --- Geometry primitives & submesh builder ---

type mgdbVec3 struct {
	x, y, z float64
}

type mgdbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mgdbSubmesh) addVertex(p, n mgdbVec3, u, v float64) uint32 {
	nx, ny, nz := mgdbNormalize3(n.x, n.y, n.z)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mgdbSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mgdbSubmesh) addQuad(p0, p1, p2, p3, n mgdbVec3, uScale, vScale float64) {
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, uScale, 0)
	i2 := s.addVertex(p2, n, uScale, vScale)
	i3 := s.addVertex(p3, n, 0, vScale)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func mgdbAddBox(s *mgdbSubmesh, c mgdbVec3, sx, sy, sz float64) {
	mgdbAddTransformedBox(s, sx, sy, sz, func(v mgdbVec3) mgdbVec3 {
		return mgdbVec3{c.x + v.x, c.y + v.y, c.z + v.z}
	}, func(n mgdbVec3) mgdbVec3 {
		return n
	})
}

func mgdbAddBoxRotZ(s *mgdbSubmesh, pivot, offset mgdbVec3, sx, sy, sz, angle float64) {
	ca, sa := math.Cos(angle), math.Sin(angle)
	mgdbAddTransformedBox(s, sx, sy, sz, func(v mgdbVec3) mgdbVec3 {
		lx := offset.x + v.x
		ly := offset.y + v.y
		lz := offset.z + v.z
		return mgdbVec3{
			x: pivot.x + lx*ca - ly*sa,
			y: pivot.y + lx*sa + ly*ca,
			z: pivot.z + lz,
		}
	}, func(n mgdbVec3) mgdbVec3 {
		return mgdbVec3{x: n.x*ca - n.y*sa, y: n.x*sa + n.y*ca, z: n.z}
	})
}

func mgdbAddBoxRotX(s *mgdbSubmesh, pivot, offset mgdbVec3, sx, sy, sz, angle float64) {
	ca, sa := math.Cos(angle), math.Sin(angle)
	mgdbAddTransformedBox(s, sx, sy, sz, func(v mgdbVec3) mgdbVec3 {
		lx := offset.x + v.x
		ly := offset.y + v.y
		lz := offset.z + v.z
		return mgdbVec3{
			x: pivot.x + lx,
			y: pivot.y + ly*ca - lz*sa,
			z: pivot.z + ly*sa + lz*ca,
		}
	}, func(n mgdbVec3) mgdbVec3 {
		return mgdbVec3{x: n.x, y: n.y*ca - n.z*sa, z: n.y*sa + n.z*ca}
	})
}

func mgdbAddBoxRotY(s *mgdbSubmesh, c mgdbVec3, sx, sy, sz, angle float64) {
	ca, sa := math.Cos(angle), math.Sin(angle)
	mgdbAddTransformedBox(s, sx, sy, sz, func(v mgdbVec3) mgdbVec3 {
		return mgdbVec3{
			x: c.x + v.x*ca + v.z*sa,
			y: c.y + v.y,
			z: c.z - v.x*sa + v.z*ca,
		}
	}, func(n mgdbVec3) mgdbVec3 {
		return mgdbVec3{x: n.x*ca + n.z*sa, y: n.y, z: -n.x*sa + n.z*ca}
	})
}

func mgdbAddTransformedBox(s *mgdbSubmesh, sx, sy, sz float64, xformPos, xformNorm func(mgdbVec3) mgdbVec3) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		p [4]mgdbVec3
		n mgdbVec3
		u float64
		v float64
	}{
		// +Z
		{
			p: [4]mgdbVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			n: mgdbVec3{0, 0, 1}, u: sx, v: sy,
		},
		// -Z
		{
			p: [4]mgdbVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			n: mgdbVec3{0, 0, -1}, u: sx, v: sy,
		},
		// +X
		{
			p: [4]mgdbVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			n: mgdbVec3{1, 0, 0}, u: sz, v: sy,
		},
		// -X
		{
			p: [4]mgdbVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			n: mgdbVec3{-1, 0, 0}, u: sz, v: sy,
		},
		// +Y
		{
			p: [4]mgdbVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			n: mgdbVec3{0, 1, 0}, u: sx, v: sz,
		},
		// -Y
		{
			p: [4]mgdbVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			n: mgdbVec3{0, -1, 0}, u: sx, v: sz,
		},
	}
	for _, f := range faces {
		s.addQuad(
			xformPos(f.p[0]),
			xformPos(f.p[1]),
			xformPos(f.p[2]),
			xformPos(f.p[3]),
			xformNorm(f.n),
			f.u, f.v,
		)
	}
}

func mgdbAddCylinder(s *mgdbSubmesh, p0, p1 mgdbVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	dx, dy, dz := p1.x-p0.x, p1.y-p0.y, p1.z-p0.z
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-9 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (u, v, axis).
	ref := mgdbVec3{0, 1, 0}
	if math.Abs(ay) > 0.9 {
		ref = mgdbVec3{1, 0, 0}
	}
	ux, uy, uz := mgdbNormalize3(
		ref.y*az-ref.z*ay,
		ref.z*ax-ref.x*az,
		ref.x*ay-ref.y*ax,
	)
	vx, vy, vz := mgdbNormalize3(
		ay*uz-az*uy,
		az*ux-ax*uz,
		ax*uy-ay*ux,
	)

	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2 * math.Pi
		a1 := t1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		d0 := mgdbVec3{c0*ux + s0*vx, c0*uy + s0*vy, c0*uz + s0*vz}
		d1 := mgdbVec3{c1*ux + s1*vx, c1*uy + s1*vy, c1*uz + s1*vz}

		b0 := mgdbVec3{p0.x + d0.x*r0, p0.y + d0.y*r0, p0.z + d0.z*r0}
		b1 := mgdbVec3{p0.x + d1.x*r0, p0.y + d1.y*r0, p0.z + d1.z*r0}
		top0 := mgdbVec3{p1.x + d0.x*r1, p1.y + d0.y*r1, p1.z + d0.z*r1}
		top1 := mgdbVec3{p1.x + d1.x*r1, p1.y + d1.y*r1, p1.z + d1.z*r1}

		n0 := mgdbVec3{d0.x + ax*slope, d0.y + ay*slope, d0.z + az*slope}
		n1 := mgdbVec3{d1.x + ax*slope, d1.y + ay*slope, d1.z + az*slope}

		i0 := s.addVertex(b0, n0, t0, 0)
		i1 := s.addVertex(b1, n1, t1, 0)
		i2 := s.addVertex(top1, n1, t1, length)
		i3 := s.addVertex(top0, n0, t0, length)
		s.addTri(i0, i1, i2)
		s.addTri(i0, i2, i3)

		if cap0 && r0 > 1e-6 {
			cn := mgdbVec3{-ax, -ay, -az}
			ic := s.addVertex(p0, cn, 0.5, 0.5)
			ia := s.addVertex(b1, cn, 0.5+0.5*c1, 0.5+0.5*s1)
			ib := s.addVertex(b0, cn, 0.5+0.5*c0, 0.5+0.5*s0)
			s.addTri(ic, ia, ib)
		}
		if cap1 && r1 > 1e-6 {
			cn := mgdbVec3{ax, ay, az}
			ic := s.addVertex(p1, cn, 0.5, 0.5)
			ia := s.addVertex(top0, cn, 0.5+0.5*c0, 0.5+0.5*s0)
			ib := s.addVertex(top1, cn, 0.5+0.5*c1, 0.5+0.5*s1)
			s.addTri(ic, ia, ib)
		}
	}
}

func mgdbAddDome(s *mgdbSubmesh, c mgdbVec3, rx, ry, rz float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 3 {
		rings = 3
	}
	for r := 0; r < rings; r++ {
		phi0 := (float64(r) / float64(rings)) * (math.Pi * 0.5)
		phi1 := (float64(r+1) / float64(rings)) * (math.Pi * 0.5)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)
		for i := 0; i < segs; i++ {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			th0 := t0 * 2 * math.Pi
			th1 := t1 * 2 * math.Pi
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			p00 := mgdbVec3{c.x + cp0*ct0*rx, c.y + sp0*ry, c.z + cp0*st0*rz}
			p10 := mgdbVec3{c.x + cp0*ct1*rx, c.y + sp0*ry, c.z + cp0*st1*rz}
			p11 := mgdbVec3{c.x + cp1*ct1*rx, c.y + sp1*ry, c.z + cp1*st1*rz}
			p01 := mgdbVec3{c.x + cp1*ct0*rx, c.y + sp1*ry, c.z + cp1*st0*rz}

			n00 := mgdbVec3{cp0 * ct0, sp0, cp0 * st0}
			n10 := mgdbVec3{cp0 * ct1, sp0, cp0 * st1}
			n11 := mgdbVec3{cp1 * ct1, sp1, cp1 * st1}
			n01 := mgdbVec3{cp1 * ct0, sp1, cp1 * st0}

			i0 := s.addVertex(p00, n00, t0, float64(r)/float64(rings))
			i1 := s.addVertex(p10, n10, t1, float64(r)/float64(rings))
			i2 := s.addVertex(p11, n11, t1, float64(r+1)/float64(rings))
			i3 := s.addVertex(p01, n01, t0, float64(r+1)/float64(rings))
			s.addTri(i0, i2, i1)
			if r < rings-1 {
				s.addTri(i0, i3, i2)
			}
		}
	}
}

func mgdbAddPyramid(s *mgdbSubmesh, baseCenter mgdbVec3, bw, bd, height float64) {
	hw, hd := bw*0.5, bd*0.5
	apex := mgdbVec3{baseCenter.x, baseCenter.y + height, baseCenter.z}
	fl := mgdbVec3{baseCenter.x - hw, baseCenter.y, baseCenter.z + hd}
	fr := mgdbVec3{baseCenter.x + hw, baseCenter.y, baseCenter.z + hd}
	br := mgdbVec3{baseCenter.x + hw, baseCenter.y, baseCenter.z - hd}
	bl := mgdbVec3{baseCenter.x - hw, baseCenter.y, baseCenter.z - hd}

	addSlope := func(a, b, c mgdbVec3) {
		n := mgdbTriNormal(a, b, c)
		i0 := s.addVertex(a, n, 0, 0)
		i1 := s.addVertex(b, n, 1, 0)
		i2 := s.addVertex(c, n, 0.5, 1)
		s.addTri(i0, i1, i2)
	}
	addSlope(fl, fr, apex)
	addSlope(fr, br, apex)
	addSlope(br, bl, apex)
	addSlope(bl, fl, apex)
	s.addQuad(bl, br, fr, fl, mgdbVec3{0, -1, 0}, bw, bd)
}

func mgdbAddArch(s *mgdbSubmesh, center mgdbVec3, radius, depth, thickness float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	rIn := radius
	rOut := radius + thickness
	hz := depth * 0.5
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * math.Pi
		a1 := float64(i+1) / float64(segs) * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0F := mgdbVec3{center.x + c0*rIn, center.y + s0*rIn, center.z + hz}
		in1F := mgdbVec3{center.x + c1*rIn, center.y + s1*rIn, center.z + hz}
		out0F := mgdbVec3{center.x + c0*rOut, center.y + s0*rOut, center.z + hz}
		out1F := mgdbVec3{center.x + c1*rOut, center.y + s1*rOut, center.z + hz}

		in0B := mgdbVec3{center.x + c0*rIn, center.y + s0*rIn, center.z - hz}
		in1B := mgdbVec3{center.x + c1*rIn, center.y + s1*rIn, center.z - hz}
		out0B := mgdbVec3{center.x + c0*rOut, center.y + s0*rOut, center.z - hz}
		out1B := mgdbVec3{center.x + c1*rOut, center.y + s1*rOut, center.z - hz}

		// Front (+Z) and back (-Z) arch faces.
		s.addQuad(in0F, out0F, out1F, in1F, mgdbVec3{0, 0, 1}, thickness, 0.2)
		s.addQuad(out0B, in0B, in1B, out1B, mgdbVec3{0, 0, -1}, thickness, 0.2)

		// Outer and inner curved surfaces.
		am := (a0 + a1) * 0.5
		nOut := mgdbVec3{math.Cos(am), math.Sin(am), 0}
		nIn := mgdbVec3{-math.Cos(am), -math.Sin(am), 0}
		s.addQuad(out0B, out1B, out1F, out0F, nOut, 0.2, depth)
		s.addQuad(in0F, in1F, in1B, in0B, nIn, 0.2, depth)
	}
}

func mgdbAddSandbag(s *mgdbSubmesh, c mgdbVec3, lenX, heightY, depthZ, yaw float64) {
	// Chamfered pillow-like sandbag composed of core box plus tapered end caps.
	mgdbAddBoxRotY(s, c, lenX*0.76, heightY, depthZ, yaw)
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	for _, side := range []float64{-1, 1} {
		off := side * lenX * 0.42
		ec := mgdbVec3{c.x + off*ca, c.y - heightY*0.06, c.z - off*sa}
		mgdbAddBoxRotY(s, ec, lenX*0.18, heightY*0.72, depthZ*0.84, yaw)
	}
}

// --- Math, color, RNG, and file helpers ---

type mgdbRNG struct {
	state uint64
}

func mgdbNewRNG(seed int64) *mgdbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mgdbRNG{state: s}
}

func (r *mgdbRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgdbRNG) float64() float64 {
	return float64(r.next()>>11) * (1.0 / (1 << 53))
}

func mgdbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mgdbTriNormal(a, b, c mgdbVec3) mgdbVec3 {
	ux, uy, uz := b.x-a.x, b.y-a.y, b.z-a.z
	vx, vy, vz := c.x-a.x, c.y-a.y, c.z-a.z
	nx, ny, nz := mgdbNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
	return mgdbVec3{nx, ny, nz}
}

func mgdbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mgdbSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mgdbHexToLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mgdbSRGBToLinear(float64(r) / 255.0),
		mgdbSRGBToLinear(float64(g) / 255.0),
		mgdbSRGBToLinear(float64(b) / 255.0),
	}
}

func mgdbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-guardbooth-*.tmp")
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
