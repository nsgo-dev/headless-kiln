package meshsa

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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
	msdsDefaultPreset    = "telescope"
	msdsDefaultScale     = 1.0
	msdsDefaultElevation = 45.0
	msdsDefaultAzimuth   = 0.0
	msdsDefaultBeacon    = true
	msdsDefaultSeed      = int64(1)

	msdsMinElevation = 15.0
	msdsMaxElevation = 85.0
	msdsMinAzimuth   = 0.0
	msdsMaxAzimuth   = 360.0

	msdsBeaconEmissiveScale = float32(3.4)
	msdsCoreEmissiveScale   = float32(3.8)
)

var MeshsatellitedishCommand = &clikit.Command{
	Name:    "meshsatellitedish",
	Summary: "Generate procedural radio telescope, military radar, rooftop satellite dish, comms array, radome, sci-fi uplink, ribbed radio dish, pedestal dish, and concrete-pier telescope GLBs",
	Define:  msdsDefine,
}

type msdsOptions struct {
	Preset    string
	Scale     float64
	Elevation float64
	Azimuth   float64
	Beacon    bool
	Finish    string
	Seed      int64
}

type msdsReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	Elevation   float64    `json:"elevation"`
	Azimuth     float64    `json:"azimuth"`
	Beacon      bool       `json:"beacon"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Materials   int        `json:"materials"`
	HasEmissive bool       `json:"hasEmissive"`
	Bytes       int        `json:"bytes,omitempty"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type msdsResult struct {
	clikit.Result
	msdsReport
}

func msdsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		preset    string
		scale     float64
		elevation float64
		azimuth   float64
		beacon    bool
		finish    string
		seed      int64
		asJSON    bool
		radio     mrddsFlags
		radar     mrdrFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", msdsDefaultPreset, "dish `style`: telescope, military, rooftop, array, radome, or scifi; observatory, tactical or rooftop-sled for the ribbed deep-space observatory, tactical uplink and sled-mounted rooftop telecom radio dishes, which take -diameter, -height, -ribs, -lit, -finish white, olive, arctic, weathered or industrial, -yaw at any angle and -elev 0 to 90, and default to -elev 35; or pedestal, rooftop-plate or observatory-pier for the pedestal satellite dish, footplate rooftop dish and concrete-pier radio telescope, which take -diameter 0.3 to 50, the color flags, -yaw -180 to 180 and -elev 0 to 85, and default to -elev 35")
	fs.Float64Var(&scale, "scale", msdsDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.Float64Var(&elevation, "elev", msdsDefaultElevation, "dish elevation tilt angle in `degrees` (15..85)")
	fs.Float64Var(&azimuth, "yaw", msdsDefaultAzimuth, "dish azimuth yaw rotation in `degrees` (0..360)")
	fs.BoolVar(&beacon, "beacon", msdsDefaultBeacon, "include red aviation/status warning beacon")
	fs.StringVar(&finish, "finish", "", "surface `finish`: white, olive, galvanized, rusted, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", msdsDefaultSeed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	radio.define(fs)
	radar.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh satellitedish takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh satellitedish needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mrddsPresets[preset]; ok {
			return mrddsRun(a, set, mrddsArgs{
				preset: preset, elevation: elevation, azimuth: azimuth, finish: finish, seed: seed, out: outPath, asJSON: asJSON, flags: radio,
			})
		}
		if _, ok := mrdrPresets[preset]; ok {
			return mrdrRun(a, set, mrdrArgs{
				preset: preset, diameter: radio.diameter, elevation: elevation, azimuth: azimuth, out: outPath, asJSON: asJSON, flags: radar,
			})
		}
		if !msdsValidPreset(preset) {
			return clikit.Usagef("-style must be telescope, military, rooftop, array, radome, scifi, observatory, tactical, rooftop-sled, pedestal, rooftop-plate, or observatory-pier, got %q", preset)
		}
		for _, names := range [][]string{{"diameter"}, mrddsOnly, mrdrOnly} {
			for _, name := range names {
				if set[name] {
					return clikit.Usagef("-%s does not apply to -style %s", name, preset)
				}
			}
		}
		if !msdsIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if !msdsIsFinite(elevation) || elevation < msdsMinElevation || elevation > msdsMaxElevation {
			return clikit.Usagef("-elev must be in [%.0f, %.0f], got %v", msdsMinElevation, msdsMaxElevation, elevation)
		}
		if !msdsIsFinite(azimuth) || azimuth < msdsMinAzimuth || azimuth > msdsMaxAzimuth {
			return clikit.Usagef("-yaw must be in [%.0f, %.0f], got %v", msdsMinAzimuth, msdsMaxAzimuth, azimuth)
		}
		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !msdsValidFinish(finish) {
			return clikit.Usagef("-finish must be white, olive, galvanized, rusted, or scifi, got %q", finish)
		}

		opts := msdsOptions{
			Preset:    preset,
			Scale:     scale,
			Elevation: elevation,
			Azimuth:   azimuth,
			Beacon:    beacon,
			Finish:    finish,
			Seed:      seed,
		}
		rep, err := msdsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msdsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsatellitedish"},
			msdsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.3g, el=%.1fdeg, az=%.1fdeg, beacon=%t, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Elevation, rep.Azimuth,
				rep.Beacon, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msdsValidPreset(p string) bool {
	switch p {
	case "telescope", "military", "rooftop", "array", "radome", "scifi":
		return true
	default:
		return false
	}
}

func msdsValidFinish(f string) bool {
	switch f {
	case "white", "olive", "galvanized", "rusted", "scifi":
		return true
	default:
		return false
	}
}

func msdsDefaultFinishForPreset(preset string) string {
	switch preset {
	case "military":
		return "olive"
	case "rooftop":
		return "galvanized"
	case "scifi":
		return "scifi"
	default:
		return "white"
	}
}

type msdsPalette struct {
	reflector      [3]float64
	reflectorRough float32
	reflectorMetal float32

	truss      [3]float64
	trussRough float32
	trussMetal float32

	feed      [3]float64
	feedRough float32
	feedMetal float32

	pedestal      [3]float64
	pedestalRough float32
	pedestalMetal float32

	radome      [3]float64
	radomeRough float32
	radomeMetal float32

	beacon [3]float64
	core   [3]float64
}

func msdsPaletteForFinish(finish string) msdsPalette {
	mustHex := func(h string) [3]float64 {
		c, _ := msdsParseHexLinear(h)
		return c
	}
	switch finish {
	case "olive":
		return msdsPalette{
			reflector:      mustHex("#556146"),
			reflectorRough: 0.62,
			reflectorMetal: 0.25,
			truss:          mustHex("#424943"),
			trussRough:     0.54,
			trussMetal:     0.68,
			feed:           mustHex("#242825"),
			feedRough:      0.58,
			feedMetal:      0.45,
			pedestal:       mustHex("#62665c"),
			pedestalRough:  0.84,
			pedestalMetal:  0.12,
			radome:         mustHex("#c9cbbd"),
			radomeRough:    0.52,
			radomeMetal:    0.04,
			beacon:         mustHex("#ff2820"),
			core:           mustHex("#64ff88"),
		}
	case "galvanized":
		return msdsPalette{
			reflector:      mustHex("#aeb6be"),
			reflectorRough: 0.38,
			reflectorMetal: 0.66,
			truss:          mustHex("#8f9aa4"),
			trussRough:     0.40,
			trussMetal:     0.78,
			feed:           mustHex("#2c3138"),
			feedRough:      0.52,
			feedMetal:      0.42,
			pedestal:       mustHex("#9a9b97"),
			pedestalRough:  0.86,
			pedestalMetal:  0.08,
			radome:         mustHex("#dfe3e7"),
			radomeRough:    0.45,
			radomeMetal:    0.06,
			beacon:         mustHex("#ff2424"),
			core:           mustHex("#66ccff"),
		}
	case "rusted":
		return msdsPalette{
			reflector:      mustHex("#9d6a51"),
			reflectorRough: 0.82,
			reflectorMetal: 0.34,
			truss:          mustHex("#764835"),
			trussRough:     0.84,
			trussMetal:     0.44,
			feed:           mustHex("#3b2b24"),
			feedRough:      0.78,
			feedMetal:      0.38,
			pedestal:       mustHex("#837b72"),
			pedestalRough:  0.90,
			pedestalMetal:  0.06,
			radome:         mustHex("#c4b8a6"),
			radomeRough:    0.76,
			radomeMetal:    0.04,
			beacon:         mustHex("#ec3222"),
			core:           mustHex("#ff8b32"),
		}
	case "scifi":
		return msdsPalette{
			reflector:      mustHex("#3c485a"),
			reflectorRough: 0.30,
			reflectorMetal: 0.74,
			truss:          mustHex("#262f3d"),
			trussRough:     0.34,
			trussMetal:     0.80,
			feed:           mustHex("#181d25"),
			feedRough:      0.42,
			feedMetal:      0.62,
			pedestal:       mustHex("#2d3442"),
			pedestalRough:  0.48,
			pedestalMetal:  0.54,
			radome:         mustHex("#cfd9e6"),
			radomeRough:    0.34,
			radomeMetal:    0.16,
			beacon:         mustHex("#ff2244"),
			core:           mustHex("#26e6ff"),
		}
	default: // white
		return msdsPalette{
			reflector:      mustHex("#e8eaed"),
			reflectorRough: 0.46,
			reflectorMetal: 0.14,
			truss:          mustHex("#8d969f"),
			trussRough:     0.42,
			trussMetal:     0.74,
			feed:           mustHex("#2c3137"),
			feedRough:      0.50,
			feedMetal:      0.48,
			pedestal:       mustHex("#a9a8a2"),
			pedestalRough:  0.86,
			pedestalMetal:  0.08,
			radome:         mustHex("#f0f2f5"),
			radomeRough:    0.42,
			radomeMetal:    0.04,
			beacon:         mustHex("#ff2424"),
			core:           mustHex("#38d9ff"),
		}
	}
}

type msdsMats struct {
	reflector *msdsSubmesh
	truss     *msdsSubmesh
	feed      *msdsSubmesh
	pedestal  *msdsSubmesh
	radome    *msdsSubmesh
	beacon    *msdsSubmesh
	core      *msdsSubmesh
}

func msdsBuild(opts msdsOptions) (*scenemodel.Built, msdsReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = msdsDefaultPreset
	}
	if !msdsValidPreset(preset) {
		return nil, msdsReport{}, fmt.Errorf("gen mesh satellitedish: unknown style %q", opts.Preset)
	}
	scale := opts.Scale
	if scale == 0 {
		scale = msdsDefaultScale
	}
	if !msdsIsFinite(scale) || scale <= 0 {
		return nil, msdsReport{}, fmt.Errorf("gen mesh satellitedish: scale must be finite and > 0, got %v", opts.Scale)
	}
	if !msdsIsFinite(opts.Elevation) || opts.Elevation < msdsMinElevation || opts.Elevation > msdsMaxElevation {
		return nil, msdsReport{}, fmt.Errorf("gen mesh satellitedish: elevation must be in [%.0f, %.0f], got %v", msdsMinElevation, msdsMaxElevation, opts.Elevation)
	}
	if !msdsIsFinite(opts.Azimuth) || opts.Azimuth < msdsMinAzimuth || opts.Azimuth > msdsMaxAzimuth {
		return nil, msdsReport{}, fmt.Errorf("gen mesh satellitedish: azimuth must be in [%.0f, %.0f], got %v", msdsMinAzimuth, msdsMaxAzimuth, opts.Azimuth)
	}
	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = msdsDefaultFinishForPreset(preset)
	}
	if !msdsValidFinish(finish) {
		return nil, msdsReport{}, fmt.Errorf("gen mesh satellitedish: unknown finish %q", opts.Finish)
	}

	cfg := msdsOptions{
		Preset:    preset,
		Scale:     scale,
		Elevation: opts.Elevation,
		Azimuth:   opts.Azimuth,
		Beacon:    opts.Beacon,
		Finish:    finish,
		Seed:      opts.Seed,
	}

	mats := &msdsMats{
		reflector: &msdsSubmesh{},
		truss:     &msdsSubmesh{},
		feed:      &msdsSubmesh{},
		pedestal:  &msdsSubmesh{},
		radome:    &msdsSubmesh{},
		beacon:    &msdsSubmesh{},
		core:      &msdsSubmesh{},
	}
	rng := msdsNewRNG(cfg.Seed)

	switch cfg.Preset {
	case "telescope":
		msdsBuildTelescope(cfg, rng, mats)
	case "military":
		msdsBuildMilitary(cfg, rng, mats)
	case "rooftop":
		msdsBuildRooftop(cfg, rng, mats)
	case "array":
		msdsBuildArray(cfg, rng, mats)
	case "radome":
		msdsBuildRadome(cfg, rng, mats)
	case "scifi":
		msdsBuildSciFi(cfg, rng, mats)
	}

	allSubs := []*msdsSubmesh{
		mats.reflector,
		mats.truss,
		mats.feed,
		mats.pedestal,
		mats.radome,
		mats.beacon,
		mats.core,
	}

	// Apply uniform scale.
	if math.Abs(cfg.Scale-1.0) > 1e-9 {
		sc := float32(cfg.Scale)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].X *= sc
				sm.positions[i].Y *= sc
				sm.positions[i].Z *= sc
			}
		}
	}

	// Ground geometry cleanly on Y = 0.
	minY := math.Inf(1)
	for _, sm := range allSubs {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	pal := msdsPaletteForFinish(cfg.Finish)
	type msdsSlot struct {
		name      string
		sub       *msdsSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []msdsSlot{
		{
			name:      "dish_reflector",
			sub:       mats.reflector,
			color:     pal.reflector,
			roughness: pal.reflectorRough,
			metallic:  pal.reflectorMetal,
		},
		{
			name:      "dish_truss",
			sub:       mats.truss,
			color:     pal.truss,
			roughness: pal.trussRough,
			metallic:  pal.trussMetal,
		},
		{
			name:      "dish_feed",
			sub:       mats.feed,
			color:     pal.feed,
			roughness: pal.feedRough,
			metallic:  pal.feedMetal,
		},
		{
			name:      "dish_pedestal",
			sub:       mats.pedestal,
			color:     pal.pedestal,
			roughness: pal.pedestalRough,
			metallic:  pal.pedestalMetal,
		},
		{
			name:      "dish_radome",
			sub:       mats.radome,
			color:     pal.radome,
			roughness: pal.radomeRough,
			metallic:  pal.radomeMetal,
		},
		{
			name:      "dish_beacon",
			sub:       mats.beacon,
			color:     pal.beacon,
			roughness: 0.22,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: float32(pal.beacon[0]) * msdsBeaconEmissiveScale,
				Y: float32(pal.beacon[1]) * msdsBeaconEmissiveScale,
				Z: float32(pal.beacon[2]) * msdsBeaconEmissiveScale,
			},
		},
		{
			name:      "dish_core",
			sub:       mats.core,
			color:     pal.core,
			roughness: 0.16,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: float32(pal.core[0]) * msdsCoreEmissiveScale,
				Y: float32(pal.core[1]) * msdsCoreEmissiveScale,
				Z: float32(pal.core[2]) * msdsCoreEmissiveScale,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name: sl.name,
				BaseColor: math3d.Vec4{
					X: float32(sl.color[0]),
					Y: float32(sl.color[1]),
					Z: float32(sl.color[2]),
					W: 1.0,
				},
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("satellite_dish")
	if err := root.AddChild(node); err != nil {
		return nil, msdsReport{}, fmt.Errorf("gen mesh satellitedish: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"satellite_dish": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "satellite_dish",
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

	rep := msdsReport{
		Preset:      cfg.Preset,
		Finish:      cfg.Finish,
		Scale:       cfg.Scale,
		Elevation:   cfg.Elevation,
		Azimuth:     cfg.Azimuth,
		Beacon:      cfg.Beacon,
		Seed:        cfg.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   msdsCleanVec3(bMin),
		BoundsMax:   msdsCleanVec3(bMax),
	}
	return built, rep, nil
}

func msdsWriteGLB(outPath string, opts msdsOptions) (msdsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msdsReport{}, errors.New("gen mesh satellitedish: output path is required")
	}
	built, rep, err := msdsBuild(opts)
	if err != nil {
		return msdsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msdsReport{}, fmt.Errorf("gen mesh satellitedish: export glb: %w", err)
	}
	if err := msdsWriteFileAtomic(outPath, glbBytes); err != nil {
		return msdsReport{}, fmt.Errorf("gen mesh satellitedish: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// --- Presets ---

// msdsBuildTelescope builds a deep-space VLA/DSN parabolic radio telescope dish
// with ribbed radial truss backing, quad feed-horn struts, Cassegrain sub-reflector,
// concrete azimuth pedestal, and elevation gear yoke.
func msdsBuildTelescope(cfg msdsOptions, rng *msdsRNG, mats *msdsMats) {
	az := msdsDegToRad(cfg.Azimuth)
	el := msdsDegToRad(cfg.Elevation)
	azFrame := msdsNewYawFrame(msdsVec3{0, 0, 0}, az)

	// Stepped octagonal concrete azimuth pedestal.
	msdsAddCylinder(mats.pedestal, msdsVec3{0, 0, 0}, msdsVec3{0, 0.55, 0}, 3.1, 2.95, 8, true)
	msdsAddCylinder(mats.pedestal, msdsVec3{0, 0.55, 0}, msdsVec3{0, 3.6, 0}, 2.25, 1.95, 8, true)
	msdsAddCylinder(mats.pedestal, msdsVec3{0, 3.6, 0}, msdsVec3{0, 4.05, 0}, 2.15, 2.15, 16, true)

	// Access doorway recess on pedestal base.
	msdsAddBoxLocal(mats.feed, msdsIdentityFrame(), msdsVec3{0, 1.35, 2.08}, msdsVec3{0.95, 1.7, 0.25})
	msdsAddBoxLocal(mats.truss, msdsIdentityFrame(), msdsVec3{0, 2.26, 2.12}, msdsVec3{1.15, 0.14, 0.35})

	// Azimuth slewing gear ring.
	msdsAddCylinder(mats.truss, msdsVec3{0, 4.05, 0}, msdsVec3{0, 4.42, 0}, 2.02, 2.02, 24, true)

	// Rotating azimuth cabin and twin A-frame elevation yoke arms.
	msdsAddBoxLocal(mats.pedestal, azFrame, msdsVec3{0, 5.15, -0.15}, msdsVec3{2.8, 1.45, 2.6})
	// Rear equipment louver box.
	msdsAddBoxLocal(mats.feed, azFrame, msdsVec3{0, 5.15, -1.52}, msdsVec3{1.6, 0.9, 0.24})

	pivotY := 7.15
	for _, side := range []float64{-1, 1} {
		xBase := side * 1.45
		xTop := side * 1.72
		msdsAddCylinderLocal(mats.truss, azFrame, msdsVec3{xBase, 5.6, 0.95}, msdsVec3{xTop, pivotY, 0}, 0.26, 0.22, 10, true)
		msdsAddCylinderLocal(mats.truss, azFrame, msdsVec3{xBase, 5.6, -0.95}, msdsVec3{xTop, pivotY, 0}, 0.26, 0.22, 10, true)
		msdsAddBoxLocal(mats.truss, azFrame, msdsVec3{xTop, pivotY, 0}, msdsVec3{0.46, 0.56, 0.68})
	}
	// Elevation trunnion axle.
	msdsAddCylinderLocal(mats.truss, azFrame, msdsVec3{-2.05, pivotY, 0}, msdsVec3{2.05, pivotY, 0}, 0.24, 0.24, 14, true)

	// Dish frame tilted by elevation at the trunnion pivot.
	dishOrigin := msdsVec3{0, pivotY, 0}
	dishFrame := msdsNewDishFrame(dishOrigin, az, el)

	// Semicircular elevation gear sector under the dish hub.
	gearSegs := 14
	gearR := 1.85
	for i := 0; i < gearSegs; i++ {
		a0 := -math.Pi*0.42 + math.Pi*0.84*float64(i)/float64(gearSegs)
		a1 := -math.Pi*0.42 + math.Pi*0.84*float64(i+1)/float64(gearSegs)
		p0 := msdsVec3{0, -gearR * math.Cos(a0), gearR * math.Sin(a0)}
		p1 := msdsVec3{0, -gearR * math.Cos(a1), gearR * math.Sin(a1)}
		msdsAddCylinderLocal(mats.truss, dishFrame, p0, p1, 0.14, 0.14, 8, true)
		if i%3 == 0 {
			msdsAddCylinderLocal(mats.truss, dishFrame, msdsVec3{0, -0.35, 0}, p0, 0.08, 0.08, 6, true)
		}
	}

	// Main parabolic dish assembly (vertex offset slightly forward of pivot).
	dishR := 5.2 + (rng.float64()-0.5)*0.12
	focal := 3.7
	vertexOffset := 0.85
	vFrame := msdsTranslateLocal(dishFrame, msdsVec3{0, vertexOffset, 0})

	// Backing drum hub connecting trunnion to dish vertex.
	msdsAddCylinderLocal(mats.truss, dishFrame, msdsVec3{0, -0.25, 0}, msdsVec3{0, vertexOffset + 0.08, 0}, 1.35, 1.55, 16, true)

	// Parabolic dish shell + radial truss ribs + concentric rings.
	msdsAddParabolicDish(mats.reflector, mats.truss, vFrame, dishR, focal, 0.14, 28, 7, 12, 2, 1.0)

	// Central Cassegrain feed horn protruding from dish vertex.
	msdsAddCylinderLocal(mats.feed, vFrame, msdsVec3{0, -0.05, 0}, msdsVec3{0, 1.15, 0}, 0.42, 0.24, 14, true)
	msdsAddCylinderLocal(mats.feed, vFrame, msdsVec3{0, 1.15, 0}, msdsVec3{0, 1.32, 0}, 0.28, 0.34, 14, true)

	// Quad tripod feed-horn struts converging to Cassegrain sub-reflector.
	subY := focal * 0.92
	strutAttachR := dishR * 0.66
	strutAttachY := (strutAttachR * strutAttachR) / (4.0 * focal)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		base := msdsVec3{strutAttachR * math.Cos(ang), strutAttachY, strutAttachR * math.Sin(ang)}
		top := msdsVec3{0.58 * math.Cos(ang), subY, 0.58 * math.Sin(ang)}
		msdsAddCylinderLocal(mats.truss, vFrame, base, top, 0.11, 0.08, 8, true)
	}
	// Cassegrain sub-reflector cap and housing.
	msdsAddCylinderLocal(mats.reflector, vFrame, msdsVec3{0, subY - 0.14, 0}, msdsVec3{0, subY + 0.06, 0}, 0.72, 0.86, 16, true)
	msdsAddCylinderLocal(mats.feed, vFrame, msdsVec3{0, subY + 0.06, 0}, msdsVec3{0, subY + 0.44, 0}, 0.58, 0.32, 14, true)

	if cfg.Beacon {
		msdsAddBeaconUnit(mats.truss, mats.beacon, vFrame, msdsVec3{0, subY + 0.44, 0}, 0.32, 0.16)
	}
}

// msdsBuildMilitary builds an armored military tracking radar dish with rotating
// turret bunker base, reinforced mesh ribs, and warning beacon.
func msdsBuildMilitary(cfg msdsOptions, rng *msdsRNG, mats *msdsMats) {
	az := msdsDegToRad(cfg.Azimuth)
	el := msdsDegToRad(cfg.Elevation)
	azFrame := msdsNewYawFrame(msdsVec3{0, 0, 0}, az)

	// Armored hexagonal bunker plinth with sloped glacis.
	msdsAddCylinder(mats.pedestal, msdsVec3{0, 0, 0}, msdsVec3{0, 0.45, 0}, 2.75, 2.65, 6, true)
	msdsAddCylinder(mats.pedestal, msdsVec3{0, 0.45, 0}, msdsVec3{0, 2.05, 0}, 2.45, 2.05, 6, true)

	// Armored hatch and cooling vents around bunker.
	msdsAddBoxLocal(mats.feed, msdsIdentityFrame(), msdsVec3{0, 1.05, 2.02}, msdsVec3{0.95, 1.15, 0.22})
	for _, side := range []float64{-1, 1} {
		msdsAddBoxLocal(mats.feed, msdsIdentityFrame(), msdsVec3{side * 1.85, 1.35, 0}, msdsVec3{0.25, 0.55, 0.95})
	}

	// Turret race ring.
	msdsAddCylinder(mats.truss, msdsVec3{0, 2.05, 0}, msdsVec3{0, 2.35, 0}, 1.65, 1.65, 18, true)

	// Rotating armored turret housing.
	msdsAddCylinderLocal(mats.pedestal, azFrame, msdsVec3{0, 2.35, 0}, msdsVec3{0, 3.45, 0}, 1.55, 1.32, 8, true)
	// Rear armored electronics bustle.
	msdsAddBoxLocal(mats.pedestal, azFrame, msdsVec3{0, 2.95, -1.25}, msdsVec3{1.55, 0.95, 0.95})
	msdsAddBoxLocal(mats.feed, azFrame, msdsVec3{0, 2.95, -1.76}, msdsVec3{1.15, 0.55, 0.14})

	// Twin trunnion cheeks and elevation hydraulic pistons.
	pivotY := 4.15
	for _, side := range []float64{-1, 1} {
		msdsAddBoxLocal(mats.truss, azFrame, msdsVec3{side * 0.92, 3.72, 0.0}, msdsVec3{0.26, 1.15, 0.72})
		msdsAddCylinderLocal(mats.truss, azFrame, msdsVec3{side * 0.72, 3.25, -0.75}, msdsVec3{side * 0.72, 3.95, -0.32}, 0.10, 0.08, 8, true)
	}
	msdsAddCylinderLocal(mats.truss, azFrame, msdsVec3{-1.15, pivotY, 0}, msdsVec3{1.15, pivotY, 0}, 0.18, 0.18, 12, true)

	dishFrame := msdsNewDishFrame(msdsVec3{0, pivotY, 0}, az, el)
	vertexOffset := 0.55
	vFrame := msdsTranslateLocal(dishFrame, msdsVec3{0, vertexOffset, 0})

	// Rear counterweight boom and armored hub drum.
	msdsAddCylinderLocal(mats.truss, dishFrame, msdsVec3{0, -0.75, 0}, msdsVec3{0, vertexOffset + 0.05, 0}, 0.82, 0.92, 12, true)
	msdsAddBoxLocal(mats.pedestal, dishFrame, msdsVec3{0, -0.95, 0}, msdsVec3{1.15, 0.45, 0.95})

	// Rugged military radar dish with heavy ribs and rim.
	dishR := 2.85 + (rng.float64()-0.5)*0.08
	focal := 2.15
	msdsAddParabolicDish(mats.reflector, mats.truss, vFrame, dishR, focal, 0.11, 24, 6, 8, 2, 1.0)

	// Three heavy armored feed struts and radar horn with dipole bars.
	hornY := focal * 0.95
	attachR := dishR * 0.72
	attachY := (attachR * attachR) / (4.0 * focal)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		base := msdsVec3{attachR * math.Cos(ang), attachY, attachR * math.Sin(ang)}
		top := msdsVec3{0.26 * math.Cos(ang), hornY, 0.26 * math.Sin(ang)}
		msdsAddCylinderLocal(mats.truss, vFrame, base, top, 0.085, 0.065, 8, true)
	}
	msdsAddCylinderLocal(mats.feed, vFrame, msdsVec3{0, hornY - 0.22, 0}, msdsVec3{0, hornY + 0.24, 0}, 0.24, 0.30, 12, true)
	msdsAddCylinderLocal(mats.truss, vFrame, msdsVec3{-0.48, hornY + 0.08, 0}, msdsVec3{0.48, hornY + 0.08, 0}, 0.04, 0.04, 6, true)

	if cfg.Beacon {
		msdsAddBeaconUnit(mats.truss, mats.beacon, azFrame, msdsVec3{0.58, 3.42, -1.35}, 0.65, 0.13)
	}
}

// msdsBuildRooftop builds a compact roof-mounted offset Ku-band satellite dish
// on a galvanized mast with weighted ballast mount, LNB feed arm, and coaxial cable.
func msdsBuildRooftop(cfg msdsOptions, rng *msdsRNG, mats *msdsMats) {
	az := msdsDegToRad(cfg.Azimuth)
	el := msdsDegToRad(cfg.Elevation)
	azFrame := msdsNewYawFrame(msdsVec3{0, 0, 0}, az)

	// Non-penetrating galvanized roof ballast sled with concrete blocks.
	msdsAddBoxLocal(mats.truss, msdsIdentityFrame(), msdsVec3{0, 0.03, 0}, msdsVec3{1.10, 0.06, 1.10})
	for _, sx := range []float64{-0.36, 0.36} {
		for _, sz := range []float64{-0.36, 0.36} {
			msdsAddBoxLocal(mats.pedestal, msdsIdentityFrame(), msdsVec3{sx, 0.14, sz}, msdsVec3{0.32, 0.16, 0.32})
		}
	}

	// Vertical galvanized mast pole with diagonal tripod brace struts.
	mastH := 1.45 + (rng.float64()-0.5)*0.05
	msdsAddCylinder(mats.truss, msdsVec3{0, 0.06, 0}, msdsVec3{0, mastH, 0}, 0.045, 0.045, 14, true)
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		foot := msdsVec3{0.48 * math.Cos(ang), 0.06, 0.48 * math.Sin(ang)}
		top := msdsVec3{0.04 * math.Cos(ang), 0.82, 0.04 * math.Sin(ang)}
		msdsAddCylinder(mats.truss, foot, top, 0.022, 0.022, 8, true)
	}

	// Azimuth clamp collar & elevation bracket near top of mast.
	clampY := mastH - 0.18
	msdsAddCylinderLocal(mats.truss, azFrame, msdsVec3{0, clampY - 0.10, 0}, msdsVec3{0, clampY + 0.10, 0}, 0.075, 0.075, 12, true)
	msdsAddBoxLocal(mats.truss, azFrame, msdsVec3{0, clampY, 0.12}, msdsVec3{0.14, 0.22, 0.22})

	// Offset Ku-band parabolic dish (elliptical aspect 1.15 taller than wide).
	dishOrigin := azFrame.point(msdsVec3{0, clampY, 0.24})
	dishFrame := msdsNewDishFrame(dishOrigin, az, el)
	vFrame := msdsTranslateLocal(dishFrame, msdsVec3{0, 0.08, 0})

	dishR := 0.56
	focal := 0.58
	msdsAddParabolicDish(mats.reflector, mats.truss, vFrame, dishR, focal, 0.025, 22, 5, 4, 1, 1.15)
	// Rear mounting plate.
	msdsAddBoxLocal(mats.truss, dishFrame, msdsVec3{0, 0.02, 0}, msdsVec3{0.24, 0.08, 0.28})

	// Single curved/angled LNB feed arm from lower rim bracket to offset LNB head.
	elbow := msdsVec3{0, 0.14, -0.58}
	lnbTip := msdsVec3{0, 0.62, -0.26}
	msdsAddCylinderLocal(mats.truss, vFrame, msdsVec3{0, -0.02, -0.18}, elbow, 0.024, 0.022, 8, true)
	msdsAddCylinderLocal(mats.truss, vFrame, elbow, lnbTip, 0.022, 0.020, 8, true)
	// LNB receiver head & feed cap.
	msdsAddCylinderLocal(mats.feed, vFrame, lnbTip, msdsVec3{0, 0.46, -0.12}, 0.048, 0.056, 12, true)
	msdsAddBoxLocal(mats.feed, vFrame, msdsVec3{0, 0.64, -0.32}, msdsVec3{0.08, 0.10, 0.12})

	// Coaxial cable running from LNB down feed arm, to mast, and into roof junction box.
	msdsAddCylinderLocal(mats.feed, vFrame, msdsVec3{0.02, 0.60, -0.30}, msdsVec3{0.02, 0.11, -0.56}, 0.011, 0.011, 6, true)
	msdsAddCylinderLocal(mats.feed, vFrame, msdsVec3{0.02, 0.11, -0.56}, msdsVec3{0.02, -0.04, -0.14}, 0.011, 0.011, 6, true)
	msdsAddCylinder(mats.feed, msdsVec3{0.055, clampY, 0.0}, msdsVec3{0.055, 0.10, 0.0}, 0.011, 0.011, 6, true)
	msdsAddCylinder(mats.feed, msdsVec3{0.055, 0.10, 0.0}, msdsVec3{0.42, 0.10, -0.10}, 0.011, 0.011, 6, true)
	msdsAddBoxLocal(mats.feed, msdsIdentityFrame(), msdsVec3{0.46, 0.12, -0.12}, msdsVec3{0.14, 0.12, 0.14})

	if cfg.Beacon {
		msdsAddBeaconUnit(mats.truss, mats.beacon, msdsIdentityFrame(), msdsVec3{0, mastH, 0}, 0.12, 0.045)
	}
}

// msdsBuildArray builds a triple synchronized ground-station comms dish array
// mounted on a shared concrete pad with a control kiosk and cable conduits.
func msdsBuildArray(cfg msdsOptions, rng *msdsRNG, mats *msdsMats) {
	az := msdsDegToRad(cfg.Azimuth)
	el := msdsDegToRad(cfg.Elevation)

	// Shared concrete foundation pad with perimeter curb.
	msdsAddBoxLocal(mats.pedestal, msdsIdentityFrame(), msdsVec3{0, 0.18, 0}, msdsVec3{15.4, 0.36, 6.2})
	msdsAddBoxLocal(mats.pedestal, msdsIdentityFrame(), msdsVec3{0, 0.38, -2.98}, msdsVec3{15.4, 0.14, 0.24})
	msdsAddBoxLocal(mats.pedestal, msdsIdentityFrame(), msdsVec3{0, 0.38, 2.98}, msdsVec3{15.4, 0.14, 0.24})

	// Three synchronized dishes along X.
	dishXs := []float64{-4.8, 0.0, 4.8}
	for idx, dx := range dishXs {
		// Subtle deterministic height/offset variation per pedestal.
		pedH := 2.05 + (rng.float64()-0.5)*0.08
		basePos := msdsVec3{dx, 0.36, 0.45}
		msdsAddCylinder(mats.pedestal, basePos, msdsVec3{dx, 0.36 + pedH, 0.45}, 0.92, 0.72, 10, true)
		msdsAddCylinder(mats.truss, msdsVec3{dx, 0.36 + pedH, 0.45}, msdsVec3{dx, 0.56 + pedH, 0.45}, 0.76, 0.76, 14, true)

		azFrame := msdsNewYawFrame(msdsVec3{dx, 0.56 + pedH, 0.45}, az)
		// Compact yoke fork.
		msdsAddBoxLocal(mats.truss, azFrame, msdsVec3{0, 0.18, 0}, msdsVec3{1.35, 0.32, 0.68})
		for _, side := range []float64{-0.56, 0.56} {
			msdsAddBoxLocal(mats.truss, azFrame, msdsVec3{side, 0.72, 0}, msdsVec3{0.20, 0.95, 0.42})
		}
		pivotPos := msdsVec3{dx, 0.56 + pedH + 1.05, 0.45}
		msdsAddCylinderLocal(mats.truss, azFrame, msdsVec3{-0.74, 1.05, 0}, msdsVec3{0.74, 1.05, 0}, 0.12, 0.12, 10, true)

		dishFrame := msdsNewDishFrame(pivotPos, az, el)
		vFrame := msdsTranslateLocal(dishFrame, msdsVec3{0, 0.36, 0})
		msdsAddCylinderLocal(mats.truss, dishFrame, msdsVec3{0, -0.12, 0}, msdsVec3{0, 0.40, 0}, 0.56, 0.64, 12, true)

		dishR := 2.05
		focal := 1.55
		msdsAddParabolicDish(mats.reflector, mats.truss, vFrame, dishR, focal, 0.08, 22, 5, 8, 1, 1.0)

		// Tripod struts & feed horn.
		hornY := focal * 0.92
		attachR := dishR * 0.68
		attachY := (attachR * attachR) / (4.0 * focal)
		for i := 0; i < 3; i++ {
			ang := float64(i)*2.0*math.Pi/3.0 + float64(idx)*0.2
			base := msdsVec3{attachR * math.Cos(ang), attachY, attachR * math.Sin(ang)}
			top := msdsVec3{0.18 * math.Cos(ang), hornY, 0.18 * math.Sin(ang)}
			msdsAddCylinderLocal(mats.truss, vFrame, base, top, 0.055, 0.042, 6, true)
		}
		msdsAddCylinderLocal(mats.feed, vFrame, msdsVec3{0, hornY - 0.14, 0}, msdsVec3{0, hornY + 0.18, 0}, 0.18, 0.22, 10, true)

		// Cable conduit connecting pedestal to rear trench.
		msdsAddBoxLocal(mats.feed, msdsIdentityFrame(), msdsVec3{dx, 0.42, -0.85}, msdsVec3{0.24, 0.14, 2.2})
	}
	// Main rear cable conduit trunk linking all three dishes to control kiosk.
	msdsAddBoxLocal(mats.feed, msdsIdentityFrame(), msdsVec3{0, 0.42, -1.85}, msdsVec3{10.6, 0.14, 0.28})

	// Ground-station control kiosk on the rear-left of the pad.
	kioskX, kioskZ := -5.4, -1.75
	msdsAddBoxLocal(mats.pedestal, msdsIdentityFrame(), msdsVec3{kioskX, 1.56, kioskZ}, msdsVec3{2.9, 2.4, 1.9})
	msdsAddBoxLocal(mats.truss, msdsIdentityFrame(), msdsVec3{kioskX, 2.84, kioskZ}, msdsVec3{3.15, 0.18, 2.15})
	// Kiosk door, HVAC unit, and glowing telemetry screen.
	msdsAddBoxLocal(mats.feed, msdsIdentityFrame(), msdsVec3{kioskX + 0.65, 1.32, kioskZ + 0.98}, msdsVec3{0.82, 1.85, 0.08})
	msdsAddBoxLocal(mats.truss, msdsIdentityFrame(), msdsVec3{kioskX - 1.58, 1.65, kioskZ}, msdsVec3{0.32, 0.72, 0.85})
	msdsAddBoxLocal(mats.core, msdsIdentityFrame(), msdsVec3{kioskX - 0.55, 1.75, kioskZ + 0.98}, msdsVec3{0.78, 0.48, 0.06})

	if cfg.Beacon {
		// Tall corner mast next to control kiosk with red aviation beacon.
		msdsAddBeaconUnit(mats.truss, mats.beacon, msdsIdentityFrame(), msdsVec3{kioskX - 1.25, 2.93, kioskZ - 0.75}, 2.4, 0.16)
	}
}

// msdsBuildRadome builds a geodesic white fiberglass protective radar radome
// sphere on a concrete tower pedestal beside a secondary open tracking dish.
func msdsBuildRadome(cfg msdsOptions, rng *msdsRNG, mats *msdsMats) {
	az := msdsDegToRad(cfg.Azimuth)
	el := msdsDegToRad(cfg.Elevation)

	// Shared base concrete slab connecting main radome tower and secondary dish.
	msdsAddBoxLocal(mats.pedestal, msdsIdentityFrame(), msdsVec3{1.1, 0.22, 0}, msdsVec3{10.6, 0.44, 6.8})

	// Main radome concrete tower pedestal at X = -1.2.
	radX := -1.2
	msdsAddCylinder(mats.pedestal, msdsVec3{radX, 0.44, 0}, msdsVec3{radX, 1.0, 0}, 3.15, 2.95, 12, true)
	msdsAddCylinder(mats.pedestal, msdsVec3{radX, 1.0, 0}, msdsVec3{radX, 4.1, 0}, 2.75, 2.65, 12, true)
	// Steel mounting collar ring.
	msdsAddCylinder(mats.truss, msdsVec3{radX, 4.1, 0}, msdsVec3{radX, 4.48, 0}, 2.82, 2.82, 18, true)
	// Entry vestibule.
	msdsAddBoxLocal(mats.pedestal, msdsIdentityFrame(), msdsVec3{radX, 1.55, 2.75}, msdsVec3{1.55, 2.2, 1.05})
	msdsAddBoxLocal(mats.feed, msdsIdentityFrame(), msdsVec3{radX, 1.38, 3.30}, msdsVec3{0.92, 1.75, 0.08})

	// Geodesic fiberglass radome sphere (truncated at collar ring).
	domeR := 3.55 + (rng.float64()-0.5)*0.08
	domeCenter := msdsVec3{radX, 6.65, 0}
	cutY := 4.42
	msdsAddGeodesicDome(mats.radome, mats.truss, domeCenter, domeR, cutY, 2)

	// Lightning rod apex cap + optional aviation beacon.
	apexY := domeCenter.y + domeR
	if cfg.Beacon {
		msdsAddBeaconUnit(mats.truss, mats.beacon, msdsIdentityFrame(), msdsVec3{radX, apexY - 0.04, 0}, 0.85, 0.16)
	} else {
		msdsAddCylinder(mats.truss, msdsVec3{radX, apexY - 0.04, 0}, msdsVec3{radX, apexY + 0.75, 0}, 0.05, 0.02, 8, true)
	}

	// Secondary open tracking dish on steel gantry pedestal at X = +4.4.
	secX := 4.4
	msdsAddCylinder(mats.pedestal, msdsVec3{secX, 0.44, 0}, msdsVec3{secX, 2.15, 0}, 0.85, 0.72, 10, true)
	msdsAddCylinder(mats.truss, msdsVec3{secX, 2.15, 0}, msdsVec3{secX, 2.42, 0}, 0.76, 0.76, 12, true)
	secAzFrame := msdsNewYawFrame(msdsVec3{secX, 2.42, 0}, az)
	for _, side := range []float64{-0.52, 0.52} {
		msdsAddBoxLocal(mats.truss, secAzFrame, msdsVec3{side, 0.55, 0}, msdsVec3{0.18, 0.92, 0.38})
	}
	secPivot := msdsVec3{secX, 3.25, 0}
	msdsAddCylinderLocal(mats.truss, secAzFrame, msdsVec3{-0.68, 0.83, 0}, msdsVec3{0.68, 0.83, 0}, 0.11, 0.11, 10, true)

	secDishFrame := msdsNewDishFrame(secPivot, az, el)
	secVFrame := msdsTranslateLocal(secDishFrame, msdsVec3{0, 0.32, 0})
	msdsAddCylinderLocal(mats.truss, secDishFrame, msdsVec3{0, -0.10, 0}, msdsVec3{0, 0.36, 0}, 0.48, 0.54, 10, true)
	msdsAddParabolicDish(mats.reflector, mats.truss, secVFrame, 1.80, 1.38, 0.07, 20, 5, 6, 1, 1.0)

	hornY := 1.28
	attachR := 1.22
	attachY := (attachR * attachR) / (4.0 * 1.38)
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		base := msdsVec3{attachR * math.Cos(ang), attachY, attachR * math.Sin(ang)}
		top := msdsVec3{0.16 * math.Cos(ang), hornY, 0.16 * math.Sin(ang)}
		msdsAddCylinderLocal(mats.truss, secVFrame, base, top, 0.048, 0.036, 6, true)
	}
	msdsAddCylinderLocal(mats.feed, secVFrame, msdsVec3{0, hornY - 0.12, 0}, msdsVec3{0, hornY + 0.16, 0}, 0.16, 0.20, 10, true)

	// Cable bridge between main tower and secondary pedestal.
	msdsAddBoxLocal(mats.feed, msdsIdentityFrame(), msdsVec3{2.1, 0.52, 0}, msdsVec3{3.6, 0.16, 0.42})
}

// msdsBuildSciFi builds a futuristic hexagonal-petal deep-space plasma uplink
// dish with glowing energy focal spire and articulated hydraulic legs.
func msdsBuildSciFi(cfg msdsOptions, rng *msdsRNG, mats *msdsMats) {
	az := msdsDegToRad(cfg.Azimuth)
	el := msdsDegToRad(cfg.Elevation)
	azFrame := msdsNewYawFrame(msdsVec3{0, 0, 0}, az)

	// Central octagonal power core plinth suspended above ground by 3 articulated hydraulic legs.
	coreY := 2.45
	msdsAddCylinder(mats.pedestal, msdsVec3{0, coreY - 0.65, 0}, msdsVec3{0, coreY + 0.65, 0}, 1.75, 1.55, 8, true)
	msdsAddCylinder(mats.core, msdsVec3{0, coreY - 0.18, 0}, msdsVec3{0, coreY + 0.18, 0}, 1.78, 1.78, 16, false)
	msdsAddCylinder(mats.feed, msdsVec3{0, coreY - 0.95, 0}, msdsVec3{0, coreY - 0.65, 0}, 1.15, 1.45, 8, true)

	// Three articulated hydraulic stabilizer legs at 120 degrees.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		hip := msdsVec3{1.55 * ca, coreY + 0.15, 1.55 * sa}
		knee := msdsVec3{3.05 * ca, 2.15, 3.05 * sa}
		ankle := msdsVec3{4.05 * ca, 0.36, 4.05 * sa}
		foot := msdsVec3{4.05 * ca, 0.0, 4.05 * sa}

		// Upper femur strut & lower shin strut.
		msdsAddCylinder(mats.pedestal, hip, knee, 0.34, 0.28, 8, true)
		msdsAddCylinder(mats.truss, knee, ankle, 0.26, 0.22, 8, true)
		// Hydraulic piston rod under knee.
		pistonBase := msdsVec3{1.35 * ca, coreY - 0.45, 1.35 * sa}
		pistonMid := msdsVec3{2.92 * ca, 1.75, 2.92 * sa}
		msdsAddCylinder(mats.truss, pistonBase, pistonMid, 0.12, 0.10, 8, true)
		// Knee joint housing & armored footpad.
		msdsAddSphere(mats.truss, knee, 0.36, 10, 6)
		msdsAddCylinder(mats.pedestal, foot, ankle, 0.88, 0.56, 6, true)

		if cfg.Beacon && i == 0 {
			msdsAddBeaconUnit(mats.truss, mats.beacon, msdsIdentityFrame(), msdsVec3{3.05 * ca, 2.50, 3.05 * sa}, 0.45, 0.14)
		}
	}

	// Rotating armored azimuth gimbal turret.
	msdsAddCylinderLocal(mats.truss, azFrame, msdsVec3{0, coreY + 0.65, 0}, msdsVec3{0, coreY + 1.05, 0}, 1.48, 1.48, 12, true)
	msdsAddCylinderLocal(mats.pedestal, azFrame, msdsVec3{0, coreY + 1.05, 0}, msdsVec3{0, coreY + 1.85, 0}, 1.42, 1.25, 8, true)

	// Dual futuristic canted yoke arms.
	pivotY := coreY + 3.15
	for _, side := range []float64{-1, 1} {
		msdsAddCylinderLocal(mats.pedestal, azFrame, msdsVec3{side * 1.15, coreY + 1.55, 0}, msdsVec3{side * 1.65, pivotY, 0}, 0.28, 0.24, 8, true)
		msdsAddCylinderLocal(mats.truss, azFrame, msdsVec3{side * 1.15, coreY + 1.55, -0.55}, msdsVec3{side * 1.65, pivotY, 0}, 0.16, 0.14, 8, true)
	}
	msdsAddCylinderLocal(mats.truss, azFrame, msdsVec3{-1.92, pivotY, 0}, msdsVec3{1.92, pivotY, 0}, 0.22, 0.22, 12, true)

	dishFrame := msdsNewDishFrame(msdsVec3{0, pivotY, 0}, az, el)
	vFrame := msdsTranslateLocal(dishFrame, msdsVec3{0, 0.68, 0})

	// Central hexagonal emitter ring & backing reactor drum.
	msdsAddCylinderLocal(mats.pedestal, dishFrame, msdsVec3{0, -0.35, 0}, msdsVec3{0, 0.78, 0}, 1.32, 1.45, 6, true)
	msdsAddCylinderLocal(mats.core, vFrame, msdsVec3{0, 0.08, 0}, msdsVec3{0, 0.28, 0}, 1.28, 1.18, 6, true)

	// 6 articulated hexagonal/trapezoidal parabolic dish petals with radial energy conduits.
	outerR := 4.7 + (rng.float64()-0.5)*0.12
	innerR := 1.25
	focal := 3.35
	msdsAddHexPetalDish(mats.reflector, mats.truss, mats.core, vFrame, innerR, outerR, focal, 0.14)

	// Central glowing plasma focal spire with 3 pylon struts and accelerator rings.
	spireH := focal * 1.15
	msdsAddCylinderLocal(mats.feed, vFrame, msdsVec3{0, 0.24, 0}, msdsVec3{0, spireH * 0.45, 0}, 0.42, 0.22, 6, true)
	msdsAddCylinderLocal(mats.core, vFrame, msdsVec3{0, spireH * 0.42, 0}, msdsVec3{0, spireH, 0}, 0.18, 0.08, 10, true)
	msdsAddSphereLocal(mats.core, vFrame, msdsVec3{0, spireH + 0.18, 0}, 0.34, 14, 8)

	// Concentric glowing plasma accelerator rings around focal spire.
	for _, rf := range []struct{ y, r float64 }{
		{spireH * 0.56, 0.82},
		{spireH * 0.78, 0.62},
		{spireH * 0.96, 0.44},
	} {
		msdsAddRingLocal(mats.core, vFrame, rf.y, rf.r, 0.06, 18)
	}

	// Three tapered sci-fi focal pylon struts from outer petal joints to focal ring.
	attachR := outerR * 0.74
	attachY := (attachR * attachR) / (4.0 * focal)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		base := msdsVec3{attachR * math.Cos(ang), attachY, attachR * math.Sin(ang)}
		mid := msdsVec3{1.15 * math.Cos(ang), spireH * 0.62, 1.15 * math.Sin(ang)}
		top := msdsVec3{0.58 * math.Cos(ang), spireH * 0.95, 0.58 * math.Sin(ang)}
		msdsAddCylinderLocal(mats.truss, vFrame, base, mid, 0.14, 0.10, 6, true)
		msdsAddCylinderLocal(mats.truss, vFrame, mid, top, 0.10, 0.07, 6, true)
	}
}

// --- Dish & Geodesic Builders ---

// msdsAddParabolicDish builds a solid double-sided parabolic dish (front concave,
// back convex, rim flange) plus radial backing ribs and concentric rear truss rings.
// aspectZ stretches Z relative to X (1.0 for circular, >1.0 for offset elliptical dishes).
func msdsAddParabolicDish(
	refl, truss *msdsSubmesh,
	frame msdsFrame,
	radius, focal, thickness float64,
	uSegs, vSegs, ribCount, ringCount int,
	aspectZ float64,
) {
	if uSegs < 8 {
		uSegs = 8
	}
	if vSegs < 3 {
		vSegs = 3
	}
	if aspectZ <= 0 {
		aspectZ = 1.0
	}

	parabY := func(r float64) float64 {
		return (r * r) / (4.0 * focal)
	}
	frontNorm := func(r, ca, sa float64) msdsVec3 {
		// Surface y = r^2 / (4f) => inward/upward normal proportional to (-r/(2f)*ca, 1, -r/(2f)*sa)
		slope := r / (2.0 * focal)
		return msdsUnit(msdsVec3{-slope * ca, 1.0, -slope * sa})
	}

	// Front concave reflector surface.
	for j := 0; j < vSegs; j++ {
		r0 := radius * float64(j) / float64(vSegs)
		r1 := radius * float64(j+1) / float64(vSegs)
		v0 := float64(j) / float64(vSegs)
		v1 := float64(j+1) / float64(vSegs)
		y0 := parabY(r0)
		y1 := parabY(r1)

		for i := 0; i < uSegs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(uSegs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(uSegs)
			u0 := float64(i) / float64(uSegs)
			u1 := float64(i+1) / float64(uSegs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := frame.point(msdsVec3{r0 * c0, y0, r0 * s0 * aspectZ})
			p10 := frame.point(msdsVec3{r0 * c1, y0, r0 * s1 * aspectZ})
			p11 := frame.point(msdsVec3{r1 * c1, y1, r1 * s1 * aspectZ})
			p01 := frame.point(msdsVec3{r1 * c0, y1, r1 * s0 * aspectZ})

			n00 := frame.dir(frontNorm(r0, c0, s0))
			n10 := frame.dir(frontNorm(r0, c1, s1))
			n11 := frame.dir(frontNorm(r1, c1, s1))
			n01 := frame.dir(frontNorm(r1, c0, s0))

			va := refl.addVertex(p00, n00, u0, v0)
			vb := refl.addVertex(p10, n10, u1, v0)
			vc := refl.addVertex(p11, n11, u1, v1)
			vd := refl.addVertex(p01, n01, u0, v1)
			if j == 0 {
				refl.addTri(va, vc, vd)
			} else {
				refl.addTri(va, vb, vc)
				refl.addTri(va, vc, vd)
			}

			// Back convex surface (offset along -normal / -Y by thickness).
			bp00 := frame.point(msdsVec3{r0 * c0, y0 - thickness, r0 * s0 * aspectZ})
			bp10 := frame.point(msdsVec3{r0 * c1, y0 - thickness, r0 * s1 * aspectZ})
			bp11 := frame.point(msdsVec3{r1 * c1, y1 - thickness, r1 * s1 * aspectZ})
			bp01 := frame.point(msdsVec3{r1 * c0, y1 - thickness, r1 * s0 * aspectZ})

			bn00 := msdsNeg(n00)
			bn10 := msdsNeg(n10)
			bn11 := msdsNeg(n11)
			bn01 := msdsNeg(n01)

			bva := refl.addVertex(bp00, bn00, u0, v0)
			bvb := refl.addVertex(bp10, bn10, u1, v0)
			bvc := refl.addVertex(bp11, bn11, u1, v1)
			bvd := refl.addVertex(bp01, bn01, u0, v1)
			if j == 0 {
				refl.addTri(bva, bvd, bvc)
			} else {
				refl.addTri(bva, bvc, bvb)
				refl.addTri(bva, bvd, bvc)
			}
		}
	}

	// Outer rim cap connecting front and back shells.
	yRim := parabY(radius)
	for i := 0; i < uSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(uSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(uSegs)
		u0 := float64(i) / float64(uSegs)
		u1 := float64(i+1) / float64(uSegs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pf0 := frame.point(msdsVec3{radius * c0, yRim, radius * s0 * aspectZ})
		pf1 := frame.point(msdsVec3{radius * c1, yRim, radius * s1 * aspectZ})
		pb0 := frame.point(msdsVec3{radius * c0, yRim - thickness, radius * s0 * aspectZ})
		pb1 := frame.point(msdsVec3{radius * c1, yRim - thickness, radius * s1 * aspectZ})

		n0 := frame.dir(msdsUnit(msdsVec3{c0, 0, s0}))
		n1 := frame.dir(msdsUnit(msdsVec3{c1, 0, s1}))

		v0 := truss.addVertex(pf0, n0, u0, 0)
		v1 := truss.addVertex(pf1, n1, u1, 0)
		v2 := truss.addVertex(pb1, n1, u1, 1)
		v3 := truss.addVertex(pb0, n0, u0, 1)
		truss.addTri(v0, v1, v2)
		truss.addTri(v0, v2, v3)
	}

	// Radial backing truss ribs.
	ribR := math.Max(0.018, thickness*0.55)
	for i := 0; i < ribCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(ribCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		prev := msdsVec3{radius * 0.16 * ca, parabY(radius*0.16) - thickness*1.6, radius * 0.16 * sa * aspectZ}
		steps := 3
		for s := 1; s <= steps; s++ {
			frac := 0.16 + 0.82*float64(s)/float64(steps)
			r := radius * frac
			cur := msdsVec3{r * ca, parabY(r) - thickness*1.5, r * sa * aspectZ}
			msdsAddCylinderLocal(truss, frame, prev, cur, ribR, ribR*0.85, 6, true)
			prev = cur
		}
	}

	// Concentric backing truss rings.
	for k := 1; k <= ringCount; k++ {
		frac := 0.35 + 0.55*float64(k)/float64(ringCount+1)
		r := radius * frac
		y := parabY(r) - thickness*1.8
		ringSegs := 18
		for i := 0; i < ringSegs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(ringSegs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(ringSegs)
			p0 := msdsVec3{r * math.Cos(a0), y, r * math.Sin(a0) * aspectZ}
			p1 := msdsVec3{r * math.Cos(a1), y, r * math.Sin(a1) * aspectZ}
			msdsAddCylinderLocal(truss, frame, p0, p1, ribR*0.75, ribR*0.75, 6, true)
		}
	}
}

// msdsAddHexPetalDish builds 6 sculpted parabolic trapezoidal petals separated by
// crisp seams with glowing radial energy conduits for the scifi style.
func msdsAddHexPetalDish(
	refl, truss, core *msdsSubmesh,
	frame msdsFrame,
	innerR, outerR, focal, thickness float64,
) {
	parabY := func(r float64) float64 {
		return (r * r) / (4.0 * focal)
	}
	const petals = 6
	const gapRad = 0.045
	const radialSteps = 4

	for p := 0; p < petals; p++ {
		baseAng := float64(p) * 2.0 * math.Pi / float64(petals)
		aStart := baseAng + gapRad
		aEnd := baseAng + 2.0*math.Pi/float64(petals) - gapRad
		aMid := 0.5 * (aStart + aEnd)

		for s := 0; s < radialSteps; s++ {
			r0 := innerR + (outerR-innerR)*float64(s)/float64(radialSteps)
			r1 := innerR + (outerR-innerR)*float64(s+1)/float64(radialSteps)
			y0, y1 := parabY(r0), parabY(r1)

			// Slight chamfer on the outermost petal edge.
			a0L, a0R := aStart, aEnd
			a1L, a1R := aStart, aEnd
			if s == radialSteps-1 {
				a1L += 0.055
				a1R -= 0.055
			}

			pts := [4]msdsVec3{
				{r0 * math.Cos(a0L), y0, r0 * math.Sin(a0L)},
				{r0 * math.Cos(a0R), y0, r0 * math.Sin(a0R)},
				{r1 * math.Cos(a1R), y1, r1 * math.Sin(a1R)},
				{r1 * math.Cos(a1L), y1, r1 * math.Sin(a1L)},
			}
			msdsAddThickQuadLocal(refl, frame, pts, thickness)
		}

		// Backing spine rib along petal midline.
		pIn := msdsVec3{innerR * math.Cos(aMid), parabY(innerR) - thickness*1.6, innerR * math.Sin(aMid)}
		pOut := msdsVec3{outerR * 0.94 * math.Cos(aMid), parabY(outerR*0.94) - thickness*1.6, outerR * 0.94 * math.Sin(aMid)}
		msdsAddCylinderLocal(truss, frame, pIn, pOut, 0.14, 0.09, 6, true)

		// Glowing energy conduit running along the radial seam between petals.
		seamIn := msdsVec3{innerR * math.Cos(baseAng), parabY(innerR) + 0.03, innerR * math.Sin(baseAng)}
		seamOut := msdsVec3{outerR * 0.92 * math.Cos(baseAng), parabY(outerR*0.92) + 0.03, outerR * 0.92 * math.Sin(baseAng)}
		msdsAddCylinderLocal(core, frame, seamIn, seamOut, 0.045, 0.032, 6, true)
	}
}

// msdsAddGeodesicDome builds a subdivided icosahedron geodesic dome truncated at cutY,
// with flat-shaded fiberglass triangular panels and structural frame ribs.
func msdsAddGeodesicDome(dome, frame *msdsSubmesh, center msdsVec3, radius, cutY float64, subdiv int) {
	phi := (1.0 + math.Sqrt(5.0)) * 0.5
	rawVerts := []msdsVec3{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	for i := range rawVerts {
		rawVerts[i] = msdsUnit(rawVerts[i])
	}
	type tri struct{ a, b, c msdsVec3 }
	idx := [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}
	tris := make([]tri, 0, len(idx))
	for _, t := range idx {
		tris = append(tris, tri{rawVerts[t[0]], rawVerts[t[1]], rawVerts[t[2]]})
	}
	for s := 0; s < subdiv; s++ {
		next := make([]tri, 0, len(tris)*4)
		for _, t := range tris {
			ab := msdsUnit(msdsScale(msdsAdd(t.a, t.b), 0.5))
			bc := msdsUnit(msdsScale(msdsAdd(t.b, t.c), 0.5))
			ca := msdsUnit(msdsScale(msdsAdd(t.c, t.a), 0.5))
			next = append(next,
				tri{t.a, ab, ca},
				tri{t.b, bc, ab},
				tri{t.c, ca, bc},
				tri{ab, bc, ca},
			)
		}
		tris = next
	}

	toWorld := func(u msdsVec3) msdsVec3 {
		p := msdsAdd(center, msdsScale(u, radius))
		if p.y < cutY {
			p.y = cutY
		}
		return p
	}

	for _, t := range tris {
		// Skip triangles fully below cutY.
		cy0 := center.y + t.a.y*radius
		cy1 := center.y + t.b.y*radius
		cy2 := center.y + t.c.y*radius
		if cy0 < cutY-0.15 && cy1 < cutY-0.15 && cy2 < cutY-0.15 {
			continue
		}
		pa := toWorld(t.a)
		pb := toWorld(t.b)
		pc := toWorld(t.c)
		n := msdsUnit(msdsCross(msdsSub(pb, pa), msdsSub(pc, pa)))
		if msdsDot(n, msdsSub(pa, center)) < 0 {
			pb, pc = pc, pb
			n = msdsNeg(n)
		}
		va := dome.addVertex(pa, n, 0, 0)
		vb := dome.addVertex(pb, n, 1, 0)
		vc := dome.addVertex(pc, n, 0.5, 1)
		dome.addTri(va, vb, vc)
	}

	// Subtle horizontal structural ribs around the radome.
	for _, frac := range []float64{-0.25, 0.25, 0.65} {
		y := center.y + radius*frac
		if y <= cutY+0.2 {
			continue
		}
		r := radius * math.Sqrt(math.Max(0, 1.0-frac*frac))
		segs := 20
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := msdsVec3{center.x + r*math.Cos(a0), y, center.z + r*math.Sin(a0)}
			p1 := msdsVec3{center.x + r*math.Cos(a1), y, center.z + r*math.Sin(a1)}
			msdsAddCylinder(frame, p0, p1, 0.032, 0.032, 6, false)
		}
	}
}

func msdsAddBeaconUnit(truss, beacon *msdsSubmesh, frame msdsFrame, base msdsVec3, mastH, bulbR float64) {
	top := msdsVec3{base.x, base.y + mastH, base.z}
	msdsAddCylinderLocal(truss, frame, base, top, bulbR*0.35, bulbR*0.28, 8, true)
	msdsAddCylinderLocal(truss, frame, msdsVec3{top.x, top.y - bulbR*0.2, top.z}, msdsVec3{top.x, top.y + bulbR*0.2, top.z}, bulbR*0.85, bulbR*0.85, 10, true)
	msdsAddSphereLocal(beacon, frame, msdsVec3{top.x, top.y + bulbR*0.95, top.z}, bulbR, 12, 8)
}

func msdsAddRingLocal(sm *msdsSubmesh, frame msdsFrame, y, radius, tubeR float64, segs int) {
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p0 := msdsVec3{radius * math.Cos(a0), y, radius * math.Sin(a0)}
		p1 := msdsVec3{radius * math.Cos(a1), y, radius * math.Sin(a1)}
		msdsAddCylinderLocal(sm, frame, p0, p1, tubeR, tubeR, 6, true)
	}
}

// --- Geometry Primitives ---

type msdsVec3 struct{ x, y, z float64 }

func msdsAdd(a, b msdsVec3) msdsVec3           { return msdsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func msdsSub(a, b msdsVec3) msdsVec3           { return msdsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func msdsScale(a msdsVec3, s float64) msdsVec3 { return msdsVec3{a.x * s, a.y * s, a.z * s} }
func msdsNeg(a msdsVec3) msdsVec3              { return msdsVec3{-a.x, -a.y, -a.z} }
func msdsDot(a, b msdsVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }

func msdsCross(a, b msdsVec3) msdsVec3 {
	return msdsVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func msdsLen(a msdsVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func msdsUnit(a msdsVec3) msdsVec3 {
	l := msdsLen(a)
	if l <= 1e-12 {
		return msdsVec3{0, 1, 0}
	}
	return msdsVec3{a.x / l, a.y / l, a.z / l}
}

// msdsFrame represents an orthonormal rigid transform (origin + basis vectors).
type msdsFrame struct {
	origin msdsVec3
	right  msdsVec3
	up     msdsVec3
	fwd    msdsVec3
}

func msdsIdentityFrame() msdsFrame {
	return msdsFrame{
		origin: msdsVec3{0, 0, 0},
		right:  msdsVec3{1, 0, 0},
		up:     msdsVec3{0, 1, 0},
		fwd:    msdsVec3{0, 0, 1},
	}
}

func msdsNewYawFrame(origin msdsVec3, azRad float64) msdsFrame {
	ca, sa := math.Cos(azRad), math.Sin(azRad)
	return msdsFrame{
		origin: origin,
		right:  msdsVec3{ca, 0, -sa},
		up:     msdsVec3{0, 1, 0},
		fwd:    msdsVec3{sa, 0, ca},
	}
}

// msdsNewDishFrame creates a frame whose local +Y axis aims at (azimuth, elevation).
// At elevation=90deg local +Y is world +Y; at elevation=0deg local +Y is horizontal along azimuth.
func msdsNewDishFrame(origin msdsVec3, azRad, elRad float64) msdsFrame {
	tilt := math.Pi*0.5 - elRad
	ct, st := math.Cos(tilt), math.Sin(tilt)
	yaw := msdsNewYawFrame(origin, azRad)
	// Rotate around yaw.right by tilt.
	up := msdsAdd(msdsScale(yaw.up, ct), msdsScale(yaw.fwd, st))
	fwd := msdsAdd(msdsScale(yaw.up, -st), msdsScale(yaw.fwd, ct))
	return msdsFrame{
		origin: origin,
		right:  yaw.right,
		up:     msdsUnit(up),
		fwd:    msdsUnit(fwd),
	}
}

func msdsTranslateLocal(f msdsFrame, localOffset msdsVec3) msdsFrame {
	return msdsFrame{
		origin: f.point(localOffset),
		right:  f.right,
		up:     f.up,
		fwd:    f.fwd,
	}
}

func (f msdsFrame) point(p msdsVec3) msdsVec3 {
	return msdsVec3{
		x: f.origin.x + f.right.x*p.x + f.up.x*p.y + f.fwd.x*p.z,
		y: f.origin.y + f.right.y*p.x + f.up.y*p.y + f.fwd.y*p.z,
		z: f.origin.z + f.right.z*p.x + f.up.z*p.y + f.fwd.z*p.z,
	}
}

func (f msdsFrame) dir(d msdsVec3) msdsVec3 {
	return msdsUnit(msdsVec3{
		x: f.right.x*d.x + f.up.x*d.y + f.fwd.x*d.z,
		y: f.right.y*d.x + f.up.y*d.y + f.fwd.y*d.z,
		z: f.right.z*d.x + f.up.z*d.y + f.fwd.z*d.z,
	})
}

type msdsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msdsSubmesh) addVertex(p, n msdsVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msdsSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msdsSubmesh) addQuad(p0, p1, p2, p3, n msdsVec3) {
	va := m.addVertex(p0, n, 0, 0)
	vb := m.addVertex(p1, n, 1, 0)
	vc := m.addVertex(p2, n, 1, 1)
	vd := m.addVertex(p3, n, 0, 1)
	m.addTri(va, vb, vc)
	m.addTri(va, vc, vd)
}

func msdsAddThickQuadLocal(m *msdsSubmesh, f msdsFrame, pts [4]msdsVec3, thickness float64) {
	top := [4]msdsVec3{f.point(pts[0]), f.point(pts[1]), f.point(pts[2]), f.point(pts[3])}
	bot := [4]msdsVec3{
		f.point(msdsVec3{pts[0].x, pts[0].y - thickness, pts[0].z}),
		f.point(msdsVec3{pts[1].x, pts[1].y - thickness, pts[1].z}),
		f.point(msdsVec3{pts[2].x, pts[2].y - thickness, pts[2].z}),
		f.point(msdsVec3{pts[3].x, pts[3].y - thickness, pts[3].z}),
	}
	nTop := msdsUnit(msdsCross(msdsSub(top[1], top[0]), msdsSub(top[2], top[0])))
	// Ensure top normal points along frame.up.
	if msdsDot(nTop, f.up) < 0 {
		m.addQuad(top[0], top[3], top[2], top[1], msdsNeg(nTop))
		m.addQuad(bot[0], bot[1], bot[2], bot[3], nTop)
	} else {
		m.addQuad(top[0], top[1], top[2], top[3], nTop)
		m.addQuad(bot[0], bot[3], bot[2], bot[1], msdsNeg(nTop))
	}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		edge := msdsSub(top[j], top[i])
		down := msdsSub(bot[i], top[i])
		ns := msdsUnit(msdsCross(edge, down))
		m.addQuad(top[i], top[j], bot[j], bot[i], ns)
	}
}

func msdsAddBoxLocal(m *msdsSubmesh, f msdsFrame, center, size msdsVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	c := center
	p := func(dx, dy, dz float64) msdsVec3 {
		return f.point(msdsVec3{c.x + dx, c.y + dy, c.z + dz})
	}
	// +X
	m.addQuad(p(hx, -hy, hz), p(hx, -hy, -hz), p(hx, hy, -hz), p(hx, hy, hz), f.dir(msdsVec3{1, 0, 0}))
	// -X
	m.addQuad(p(-hx, -hy, -hz), p(-hx, -hy, hz), p(-hx, hy, hz), p(-hx, hy, -hz), f.dir(msdsVec3{-1, 0, 0}))
	// +Y
	m.addQuad(p(-hx, hy, hz), p(hx, hy, hz), p(hx, hy, -hz), p(-hx, hy, -hz), f.dir(msdsVec3{0, 1, 0}))
	// -Y
	m.addQuad(p(-hx, -hy, -hz), p(hx, -hy, -hz), p(hx, -hy, hz), p(-hx, -hy, hz), f.dir(msdsVec3{0, -1, 0}))
	// +Z
	m.addQuad(p(-hx, -hy, hz), p(hx, -hy, hz), p(hx, hy, hz), p(-hx, hy, hz), f.dir(msdsVec3{0, 0, 1}))
	// -Z
	m.addQuad(p(hx, -hy, -hz), p(-hx, -hy, -hz), p(-hx, hy, -hz), p(hx, hy, -hz), f.dir(msdsVec3{0, 0, -1}))
}

func msdsAddCylinderLocal(m *msdsSubmesh, f msdsFrame, p0, p1 msdsVec3, r0, r1 float64, segs int, capped bool) {
	msdsAddCylinder(m, f.point(p0), f.point(p1), r0, r1, segs, capped)
}

func msdsAddCylinder(m *msdsSubmesh, p0, p1 msdsVec3, r0, r1 float64, segs int, capped bool) {
	axis := msdsSub(p1, p0)
	length := msdsLen(axis)
	if length <= 1e-8 || segs < 3 {
		return
	}
	up := msdsScale(axis, 1.0/length)
	ref := msdsVec3{0, 1, 0}
	if math.Abs(msdsDot(up, ref)) > 0.92 {
		ref = msdsVec3{1, 0, 0}
	}
	right := msdsUnit(msdsCross(ref, up))
	fwd := msdsCross(up, right)

	dr := r0 - r1
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		d0 := msdsAdd(msdsScale(right, c0), msdsScale(fwd, s0))
		d1 := msdsAdd(msdsScale(right, c1), msdsScale(fwd, s1))

		b0 := msdsAdd(p0, msdsScale(d0, r0))
		b1 := msdsAdd(p0, msdsScale(d1, r0))
		t1 := msdsAdd(p1, msdsScale(d1, r1))
		t0 := msdsAdd(p1, msdsScale(d0, r1))

		n0 := msdsUnit(msdsAdd(msdsScale(d0, length), msdsScale(up, dr)))
		n1 := msdsUnit(msdsAdd(msdsScale(d1, length), msdsScale(up, dr)))

		va := m.addVertex(b0, n0, u0, 0)
		vb := m.addVertex(b1, n1, u1, 0)
		vc := m.addVertex(t1, n1, u1, 1)
		vd := m.addVertex(t0, n0, u0, 1)
		m.addTri(va, vb, vc)
		m.addTri(va, vc, vd)
	}

	if !capped {
		return
	}
	if r0 > 1e-6 {
		nBot := msdsNeg(up)
		center := m.addVertex(p0, nBot, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			d := msdsAdd(msdsScale(right, c), msdsScale(fwd, s))
			ring[i] = m.addVertex(msdsAdd(p0, msdsScale(d, r0)), nBot, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
	if r1 > 1e-6 {
		center := m.addVertex(p1, up, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			d := msdsAdd(msdsScale(right, c), msdsScale(fwd, s))
			ring[i] = m.addVertex(msdsAdd(p1, msdsScale(d, r1)), up, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

func msdsAddSphereLocal(m *msdsSubmesh, f msdsFrame, center msdsVec3, r float64, uSegs, vSegs int) {
	msdsAddSphere(m, f.point(center), r, uSegs, vSegs)
}

func msdsAddSphere(m *msdsSubmesh, center msdsVec3, r float64, uSegs, vSegs int) {
	if r <= 1e-6 || uSegs < 6 || vSegs < 4 {
		return
	}
	for j := 0; j < vSegs; j++ {
		ph0 := math.Pi * float64(j) / float64(vSegs)
		ph1 := math.Pi * float64(j+1) / float64(vSegs)
		v0 := float64(j) / float64(vSegs)
		v1 := float64(j+1) / float64(vSegs)
		sp0, cp0 := math.Sin(ph0), math.Cos(ph0)
		sp1, cp1 := math.Sin(ph1), math.Cos(ph1)

		for i := 0; i < uSegs; i++ {
			th0 := 2.0 * math.Pi * float64(i) / float64(uSegs)
			th1 := 2.0 * math.Pi * float64(i+1) / float64(uSegs)
			u0 := float64(i) / float64(uSegs)
			u1 := float64(i+1) / float64(uSegs)
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			pt := func(sp, cp, ct, st float64) (msdsVec3, msdsVec3) {
				n := msdsVec3{sp * ct, cp, sp * st}
				p := msdsVec3{center.x + r*n.x, center.y + r*n.y, center.z + r*n.z}
				return p, n
			}

			p00, n00 := pt(sp0, cp0, ct0, st0)
			p10, n10 := pt(sp0, cp0, ct1, st1)
			p11, n11 := pt(sp1, cp1, ct1, st1)
			p01, n01 := pt(sp1, cp1, ct0, st0)

			va := m.addVertex(p00, n00, u0, v0)
			vb := m.addVertex(p10, n10, u1, v0)
			vc := m.addVertex(p11, n11, u1, v1)
			vd := m.addVertex(p01, n01, u0, v1)
			if j > 0 {
				m.addTri(va, vb, vc)
			}
			if j < vSegs-1 {
				m.addTri(va, vc, vd)
			}
		}
	}
}

// --- Utilities ---

type msdsRNG struct {
	state uint64
}

func msdsNewRNG(seed int64) *msdsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msdsRNG{state: s}
}

func (r *msdsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msdsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func msdsDegToRad(deg float64) float64 {
	return deg * math.Pi / 180.0
}

func msdsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msdsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msdsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msdsCleanZero(v[0]), msdsCleanZero(v[1]), msdsCleanZero(v[2])}
}

func msdsParseHexLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q", raw)
	}
	return [3]float64{
		msdsSRGBToLinear(float64(r) / 255.0),
		msdsSRGBToLinear(float64(g) / 255.0),
		msdsSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func msdsSRGBToLinear(c float64) float64 {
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

func msdsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsatellitedish-*.tmp")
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
