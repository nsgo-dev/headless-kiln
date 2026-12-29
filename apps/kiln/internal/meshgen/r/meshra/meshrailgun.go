package meshra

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/c/meshcan"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mrlgDefaultStyle  = "rifle"
	mrlgDefaultCharge = 1.0
	mrlgDefaultSeed   = int64(1)
	mrlgMinElevation  = -15.0
	mrlgMaxElevation  = 60.0
	mrlgMinCoils      = 2
	mrlgMaxCoils      = 24
	mrlgMinCharge     = 0.0
	mrlgMaxCharge     = 2.0
)

var MeshrailgunCommand = &clikit.Command{
	Name:    "meshrailgun",
	Summary: "Generate procedural sci-fi electromagnetic railgun GLBs (rifle, naval turret, tripod railcannon, siege artillery)",
	Define:  mrlgDefine,
}

type mrlgOptions struct {
	style        string
	width        float64
	depth        float64
	height       float64
	elevation    float64
	elevationSet bool
	coils        int
	coilsSet     bool
	charge       float64
	seed         int64
}

type mrlgNormalizedOpts struct {
	style     string
	width     float64
	depth     float64
	height    float64
	elevation float64
	coils     int
	charge    float64
	seed      int64
}

type mrlgReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Elevation   float64    `json:"elevation"`
	Coils       int        `json:"coils"`
	Charge      float64    `json:"charge"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mrlgResult struct {
	clikit.Result
	mrlgReport
}

func mrlgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		elevation float64
		coils     int
		charge    float64
		seed      int64
		asJSON    bool
		material  string
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrlgDefaultStyle, "railgun `style`: rifle, naval, or tripod, or siege for the wheeled railgun siege artillery, which takes -width 1.2..8, -depth 2.5..16, -height 1..6, -elev -5..70 (default 15) and -material and rejects -coils and -charge")
	fs.Float64Var(&width, "width", 0, "overall `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall `length` along the barrel axis in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0 uses style default)")
	fs.Float64Var(&elevation, "elev", 0, "barrel elevation pitch `angle` in degrees (-15..60; defaults to style angle when omitted)")
	fs.IntVar(&coils, "coils", 0, "number of electromagnetic accelerator `coils` along the rails (2..24; 0 uses style default)")
	fs.Float64Var(&charge, "charge", mrlgDefaultCharge, "emissive cyan charge strip `intensity` (0..2.0)")
	fs.Int64Var(&seed, "seed", mrlgDefaultSeed, "deterministic PRNG `seed` for greeble and panel variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&material, "material", "", "with -style siege, material `preset`: olive, desert, german_gray, winter, scifi_dark, or scifi_white (empty uses scifi_dark)")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh railgun takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh railgun needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if style == "siege" {
			for _, name := range []string{"coils", "charge"} {
				if set[name] {
					return clikit.Usagef("-%s does not apply to -style siege", name)
				}
			}
			return meshcan.RunArtilleryGun(a, meshcan.ArtilleryGunArgs{
				Command: "meshrailgun", Style: style, Set: set, LengthFlag: "depth", ElevFlag: "elev",
				Width: width, Length: depth, Height: height, Elev: elevation, Material: material, Seed: seed, Out: outPath, JSON: asJSON,
			})
		}
		switch style {
		case "rifle", "naval", "tripod":
		default:
			return clikit.Usagef("-style must be rifle, naval, tripod, or siege, got %q", style)
		}
		if set["material"] {
			return clikit.Usagef("-material applies to -style siege only")
		}

		if !mrlgIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mrlgIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if !mrlgIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if !mrlgIsFinite(elevation) || elevation < mrlgMinElevation || elevation > mrlgMaxElevation {
			return clikit.Usagef("-elev must be in [%.0f, %.0f], got %v", mrlgMinElevation, mrlgMaxElevation, elevation)
		}
		if !mrlgIsFinite(charge) || charge < mrlgMinCharge || charge > mrlgMaxCharge {
			return clikit.Usagef("-charge must be in [%.1f, %.1f], got %v", mrlgMinCharge, mrlgMaxCharge, charge)
		}

		elevationSet := false
		coilsSet := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "elev":
				elevationSet = true
			case "coils":
				coilsSet = true
			}
		})
		if coilsSet && (coils < mrlgMinCoils || coils > mrlgMaxCoils) {
			return clikit.Usagef("-coils must be in [%d, %d], got %d", mrlgMinCoils, mrlgMaxCoils, coils)
		}

		opts := mrlgOptions{
			style:        style,
			width:        width,
			depth:        depth,
			height:       height,
			elevation:    elevation,
			elevationSet: elevationSet,
			coils:        coils,
			coilsSet:     coilsSet,
			charge:       charge,
			seed:         seed,
		}

		rep, err := mrlgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrlgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshrailgun"},
			mrlgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, elevation=%.1fdeg, coils=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Elevation, rep.Coils, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mrlgStyleDefaults struct {
	width     float64
	depth     float64
	height    float64
	elevation float64
	coils     int
}

func mrlgDefaultsForStyle(style string) mrlgStyleDefaults {
	switch style {
	case "naval":
		return mrlgStyleDefaults{
			width:     3.60,
			depth:     8.80,
			height:    3.40,
			elevation: 14.0,
			coils:     10,
		}
	case "tripod":
		return mrlgStyleDefaults{
			width:     1.45,
			depth:     2.35,
			height:    1.35,
			elevation: 8.0,
			coils:     7,
		}
	default: // rifle
		return mrlgStyleDefaults{
			width:     0.22,
			depth:     1.55,
			height:    0.38,
			elevation: 0.0,
			coils:     8,
		}
	}
}

func mrlgNormalizeOptions(opts mrlgOptions) (mrlgNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.style))
	if style == "" {
		style = mrlgDefaultStyle
	}
	switch style {
	case "rifle", "naval", "tripod":
	default:
		return mrlgNormalizedOpts{}, fmt.Errorf("gen mesh railgun: unsupported style %q", opts.style)
	}

	defs := mrlgDefaultsForStyle(style)

	width := opts.width
	if width == 0 {
		width = defs.width
	}
	if !mrlgIsFinite(width) || width <= 0 {
		return mrlgNormalizedOpts{}, fmt.Errorf("gen mesh railgun: width must be finite and > 0, got %v", opts.width)
	}

	depth := opts.depth
	if depth == 0 {
		depth = defs.depth
	}
	if !mrlgIsFinite(depth) || depth <= 0 {
		return mrlgNormalizedOpts{}, fmt.Errorf("gen mesh railgun: depth must be finite and > 0, got %v", opts.depth)
	}

	height := opts.height
	if height == 0 {
		height = defs.height
	}
	if !mrlgIsFinite(height) || height <= 0 {
		return mrlgNormalizedOpts{}, fmt.Errorf("gen mesh railgun: height must be finite and > 0, got %v", opts.height)
	}

	elevation := defs.elevation
	if opts.elevationSet {
		elevation = opts.elevation
	}
	if !mrlgIsFinite(elevation) || elevation < mrlgMinElevation || elevation > mrlgMaxElevation {
		return mrlgNormalizedOpts{}, fmt.Errorf("gen mesh railgun: elevation must be in [%.0f, %.0f], got %v", mrlgMinElevation, mrlgMaxElevation, elevation)
	}

	coils := defs.coils
	if opts.coilsSet {
		coils = opts.coils
	}
	if coils < mrlgMinCoils || coils > mrlgMaxCoils {
		return mrlgNormalizedOpts{}, fmt.Errorf("gen mesh railgun: coils must be in [%d, %d], got %d", mrlgMinCoils, mrlgMaxCoils, coils)
	}

	charge := opts.charge
	if !mrlgIsFinite(charge) || charge < mrlgMinCharge || charge > mrlgMaxCharge {
		return mrlgNormalizedOpts{}, fmt.Errorf("gen mesh railgun: charge must be in [%.1f, %.1f], got %v", mrlgMinCharge, mrlgMaxCharge, charge)
	}

	return mrlgNormalizedOpts{
		style:     style,
		width:     width,
		depth:     depth,
		height:    height,
		elevation: elevation,
		coils:     coils,
		charge:    charge,
		seed:      opts.seed,
	}, nil
}

type mrlgMaterials struct {
	gunmetal *mrlgSubmesh
	titanium *mrlgSubmesh
	copper   *mrlgSubmesh
	polymer  *mrlgSubmesh
	emissive *mrlgSubmesh
	optic    *mrlgSubmesh
}

func (m *mrlgMaterials) all() []*mrlgSubmesh {
	return []*mrlgSubmesh{
		m.gunmetal,
		m.titanium,
		m.copper,
		m.polymer,
		m.emissive,
		m.optic,
	}
}

func mrlgBuildModel(opts mrlgOptions) (*scenemodel.Built, mrlgReport, error) {
	cfg, err := mrlgNormalizeOptions(opts)
	if err != nil {
		return nil, mrlgReport{}, err
	}

	mats := &mrlgMaterials{
		gunmetal: &mrlgSubmesh{},
		titanium: &mrlgSubmesh{},
		copper:   &mrlgSubmesh{},
		polymer:  &mrlgSubmesh{},
		emissive: &mrlgSubmesh{},
		optic:    &mrlgSubmesh{},
	}
	rng := mrlgNewRNG(cfg.seed)

	switch cfg.style {
	case "rifle":
		mrlgBuildRifle(cfg, rng, mats)
	case "naval":
		mrlgBuildNaval(cfg, rng, mats)
	case "tripod":
		mrlgBuildTripod(cfg, rng, mats)
	}

	// Scale to requested target dimensions when custom -width/-depth/-height are provided.
	mrlgFitToTargetDims(mats.all(), cfg, opts)

	// Ground cleanly onto y = 0.
	mrlgGroundAll(mats.all())

	gunmetalRGB := mrlgMustHexRGBLinear("#363c44")
	titaniumRGB := mrlgMustHexRGBLinear("#8e99a6")
	copperRGB := mrlgMustHexRGBLinear("#c4743e")
	polymerRGB := mrlgMustHexRGBLinear("#1f2328")
	cyanRGB := mrlgMustHexRGBLinear("#18d4f0")
	opticRGB := mrlgMustHexRGBLinear("#142430")

	emissiveMat := mrlgMakeMaterial("railgun_emissive_cyan", cyanRGB, 0.20, 0.10)
	if cfg.charge > 0 {
		emissiveMat.Emissive = math3d.Vec3{
			X: float32(0.08 * cfg.charge),
			Y: float32(0.85 * cfg.charge),
			Z: float32(1.00 * cfg.charge),
		}
	}

	matDefs := []struct {
		sub *mrlgSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.gunmetal,
			mat: mrlgMakeMaterial("railgun_gunmetal", gunmetalRGB, 0.48, 0.78),
		},
		{
			sub: mats.titanium,
			mat: mrlgMakeMaterial("railgun_titanium", titaniumRGB, 0.30, 0.88),
		},
		{
			sub: mats.copper,
			mat: mrlgMakeMaterial("railgun_copper", copperRGB, 0.28, 0.94),
		},
		{
			sub: mats.polymer,
			mat: mrlgMakeMaterial("railgun_polymer", polymerRGB, 0.82, 0.05),
		},
		{
			sub: mats.emissive,
			mat: emissiveMat,
		},
		{
			sub: mats.optic,
			mat: mrlgMakeMaterial("railgun_optic_glass", opticRGB, 0.08, 0.25),
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		if def.mat.Emissive.X > 0 || def.mat.Emissive.Y > 0 || def.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("railgun_" + cfg.style)
	if err := root.AddChild(node); err != nil {
		return nil, mrlgReport{}, fmt.Errorf("gen mesh railgun: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"railgun_" + cfg.style: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "railgun_" + cfg.style,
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

	rep := mrlgReport{
		Style:       cfg.style,
		Width:       mrlgRound4(bMax[0] - bMin[0]),
		Depth:       mrlgRound4(bMax[2] - bMin[2]),
		Height:      mrlgRound4(bMax[1] - bMin[1]),
		Elevation:   cfg.elevation,
		Coils:       cfg.coils,
		Charge:      cfg.charge,
		Seed:        cfg.seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mrlgCleanVec3(bMin),
		BoundsMax:   mrlgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrlgWriteGLB(outPath string, opts mrlgOptions) (mrlgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrlgReport{}, errors.New("gen mesh railgun: output path is required")
	}

	built, rep, err := mrlgBuildModel(opts)
	if err != nil {
		return mrlgReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrlgReport{}, fmt.Errorf("gen mesh railgun: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrlgReport{}, fmt.Errorf("gen mesh railgun: create output dir: %w", err)
	}
	if err := mrlgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrlgReport{}, fmt.Errorf("gen mesh railgun: write glb: %w", err)
	}

	rep.Output = outPath
	return rep, nil
}

// mrlgFrame represents a local orthonormal coordinate frame for pitched assemblies
// (e.g., an elevated barrel/mantlet assembly).
type mrlgFrame struct {
	origin mrlgVec3
	right  mrlgVec3
	up     mrlgVec3
	fwd    mrlgVec3
}

func mrlgIdentityFrame(origin mrlgVec3) mrlgFrame {
	return mrlgFrame{
		origin: origin,
		right:  mrlgVec3{1, 0, 0},
		up:     mrlgVec3{0, 1, 0},
		fwd:    mrlgVec3{0, 0, 1},
	}
}

// mrlgPitchFrame creates a frame pitched upward around +X by deg degrees
// (positive deg pitches the +Z muzzle upward toward +Y).
func mrlgPitchFrame(origin mrlgVec3, deg float64) mrlgFrame {
	rad := deg * math.Pi / 180.0
	c := math.Cos(rad)
	s := math.Sin(rad)
	return mrlgFrame{
		origin: origin,
		right:  mrlgVec3{1, 0, 0},
		up:     mrlgVec3{0, c, -s},
		fwd:    mrlgVec3{0, s, c},
	}
}

func (f mrlgFrame) pt(x, y, z float64) mrlgVec3 {
	return f.origin.add(f.right.mul(x)).add(f.up.mul(y)).add(f.fwd.mul(z))
}

func (f mrlgFrame) box(sub *mrlgSubmesh, cx, cy, cz, sx, sy, sz float64) {
	sub.addOrientedBox(f.pt(cx, cy, cz), f.right, f.up, f.fwd, sx*0.5, sy*0.5, sz*0.5)
}

func (f mrlgFrame) chamferBox(sub *mrlgSubmesh, cx, cy, cz, sx, sy, sz, bevel float64) {
	sub.addChamferedOrientedBox(f.pt(cx, cy, cz), f.right, f.up, f.fwd, sx*0.5, sy*0.5, sz*0.5, bevel)
}

func (f mrlgFrame) cylZ(sub *mrlgSubmesh, cx, cy, z0, z1, r0, r1 float64, sides int) {
	sub.addFrustum(f.pt(cx, cy, z0), f.pt(cx, cy, z1), r0, r1, sides)
}

// -----------------------------------------------------------------------------
// Style 1: Infantry Sci-Fi Sniper Railgun Rifle
// -----------------------------------------------------------------------------

func mrlgBuildRifle(cfg mrlgNormalizedOpts, rng *mrlgRNG, mats *mrlgMaterials) {
	// Rifle centerline sits at y = 0.24 above the resting plane (bipod + butt monopod at y = 0).
	// Total natural length: z in [-0.58, +0.97] (~1.55 m).
	// Pitch frame applies elevation around the receiver pivot if user specified -elev.
	pivot := mrlgVec3{0, 0.23, 0.0}
	fr := mrlgPitchFrame(pivot, cfg.elevation)

	// 1. Main Angular Receiver Chassis (z: -0.22 .. +0.26).
	fr.chamferBox(mats.gunmetal, 0, 0.0, 0.02, 0.068, 0.095, 0.48, 0.010)
	// Upper Picatinny spine & rail riser.
	fr.box(mats.titanium, 0, 0.056, 0.04, 0.036, 0.018, 0.46)
	for i := 0; i < 16; i++ {
		rz := -0.17 + float64(i)*0.028
		fr.box(mats.gunmetal, 0, 0.067, rz, 0.032, 0.008, 0.014)
	}
	// Side armor cheek panels with deterministic recessed vents & bolts.
	ventOffset := (rng.float64() - 0.5) * 0.012
	for _, side := range []float64{-1, 1} {
		fr.chamferBox(mats.gunmetal, side*0.038, 0.004, 0.01, 0.016, 0.068, 0.36, 0.004)
		// Forward handguard shroud cheeks.
		fr.chamferBox(mats.gunmetal, side*0.036, -0.004, 0.34, 0.014, 0.072, 0.26, 0.004)
		// Vent louvers on receiver side.
		for k := 0; k < 4; k++ {
			vz := -0.08 + float64(k)*0.045 + ventOffset
			fr.box(mats.titanium, side*0.047, 0.008, vz, 0.006, 0.026, 0.018)
		}
		// Emissive charge-bus strip along receiver flank.
		fr.box(mats.emissive, side*0.046, -0.022, 0.06, 0.005, 0.008, 0.28)
		// Receiver fastener rivets (seed-varied micro placement).
		for b := 0; b < 5; b++ {
			bz := -0.14 + float64(b)*0.075 + (rng.float64()-0.5)*0.006
			by := 0.028 + (rng.float64()-0.5)*0.004
			fr.box(mats.titanium, side*0.047, by, bz, 0.005, 0.007, 0.007)
		}
	}
	// Right-side charging handle.
	fr.box(mats.titanium, 0.052, 0.026, -0.04, 0.026, 0.012, 0.022)
	fr.box(mats.polymer, 0.066, 0.026, -0.04, 0.012, 0.016, 0.026)

	// 2. Bullpup Capacitor Stock & Rear Power-Cell Magazine (z: -0.58 .. -0.20).
	// Upper cheek rest & capacitor spine.
	fr.chamferBox(mats.gunmetal, 0, 0.012, -0.39, 0.060, 0.082, 0.38, 0.010)
	// Cheek pad (dark polymer).
	fr.chamferBox(mats.polymer, 0, 0.056, -0.35, 0.048, 0.020, 0.22, 0.005)
	// Lower stock strut & rear recoil buttpad.
	fr.box(mats.gunmetal, 0, -0.055, -0.44, 0.044, 0.036, 0.24)
	fr.chamferBox(mats.polymer, 0, -0.022, -0.575, 0.056, 0.140, 0.034, 0.006)
	// Rear stock folding monopod foot (grounds rear when elevation == 0).
	fr.cylZ(mats.titanium, 0, -0.125, -0.52, -0.49, 0.011, 0.011, 8)
	mats.titanium.addStrut(fr.pt(0, -0.072, -0.50), fr.pt(0, -0.22, -0.50), 0.010, 8)
	fr.box(mats.polymer, 0, -0.225, -0.50, 0.034, 0.016, 0.040)

	// Exposed twin cylindrical copper capacitor banks recessed along bullpup stock flanks.
	for _, side := range []float64{-1, 1} {
		fr.cylZ(mats.copper, side*0.034, -0.012, -0.48, -0.24, 0.016, 0.016, 12)
		// Capacitor retaining collars.
		for k := 0; k < 3; k++ {
			cz := -0.45 + float64(k)*0.09
			fr.cylZ(mats.titanium, side*0.034, -0.012, cz-0.010, cz+0.010, 0.020, 0.020, 12)
		}
		// Emissive charge cells along bullpup stock.
		for k := 0; k < 3; k++ {
			cz := -0.43 + float64(k)*0.075
			fr.box(mats.emissive, side*0.033, 0.030, cz, 0.008, 0.009, 0.044)
		}
	}

	// Detachable Bullpup Power-Cell Magazine (behind grip, z: -0.34 .. -0.23).
	fr.chamferBox(mats.polymer, 0, -0.105, -0.285, 0.052, 0.115, 0.105, 0.006)
	fr.box(mats.titanium, 0, -0.165, -0.285, 0.056, 0.016, 0.112)
	// Magazine charge-level indicator strips on both sides.
	for _, side := range []float64{-1, 1} {
		for bar := 0; bar < 4; bar++ {
			by := -0.075 - float64(bar)*0.020
			fr.box(mats.emissive, side*0.028, by, -0.285, 0.004, 0.009, 0.048)
		}
	}

	// 3. Ergonomic Angled Polymer Pistol Grip & Trigger Guard (z: -0.06 .. +0.08).
	gripTop := fr.pt(0, -0.042, 0.00)
	gripBot := fr.pt(0, -0.155, -0.038)
	gripAxis := gripBot.sub(gripTop).norm()
	gripFwd := fr.right.cross(gripAxis).norm()
	mats.polymer.addChamferedOrientedBox(
		gripTop.add(gripBot).mul(0.5),
		fr.right,
		gripAxis.mul(-1),
		gripFwd,
		0.019, 0.064, 0.026, 0.004,
	)
	// Grip pommel cap.
	mats.titanium.addOrientedBox(gripBot, fr.right, gripAxis.mul(-1), gripFwd, 0.021, 0.008, 0.028)
	// Trigger guard & trigger.
	fr.box(mats.gunmetal, 0, -0.095, 0.055, 0.018, 0.010, 0.095)
	fr.box(mats.gunmetal, 0, -0.070, 0.098, 0.018, 0.052, 0.012)
	fr.box(mats.titanium, 0, -0.066, 0.045, 0.006, 0.032, 0.010)

	// 4. Twin Parallel Electromagnetic Accelerator Rails (z: +0.24 .. +0.94).
	railStart := 0.24
	railEnd := 0.94
	railLen := railEnd - railStart
	railMid := (railStart + railEnd) * 0.5
	railGap := 0.024 // half-distance from bore center to upper/lower rail centerline

	// Upper & lower titanium rails with copper inner accelerator faces.
	for _, ySign := range []float64{-1, 1} {
		// Outer titanium structural rail beam.
		fr.chamferBox(mats.titanium, 0, ySign*(railGap+0.014), railMid, 0.042, 0.024, railLen, 0.004)
		// Inner copper electromagnetic conduction rail facing the projectile channel.
		fr.box(mats.copper, 0, ySign*(railGap-0.001), railMid, 0.028, 0.009, railLen-0.02)
		// Outer gunmetal stiffening spine rib.
		fr.box(mats.gunmetal, 0, ySign*(railGap+0.028), railMid-0.06, 0.024, 0.010, railLen-0.14)
	}

	// Emissive cyan induction core strips running inside the rail gap (left & right recessed channels).
	for _, side := range []float64{-1, 1} {
		fr.box(mats.emissive, side*0.016, 0.0, railMid, 0.005, 0.012, railLen-0.04)
	}

	// Accelerator Induction Coils spaced along the twin rails.
	coilStart := 0.28
	coilEnd := 0.87
	for i := 0; i < cfg.coils; i++ {
		t := 0.5
		if cfg.coils > 1 {
			t = float64(i) / float64(cfg.coils-1)
		}
		cz := coilStart + t*(coilEnd-coilStart)
		// Copper induction winding block bridging left & right flanks of the rails.
		for _, side := range []float64{-1, 1} {
			fr.chamferBox(mats.copper, side*0.025, 0.0, cz, 0.014, 0.072, 0.026, 0.003)
			// Titanium clamp bracket around each coil.
			fr.box(mats.titanium, side*0.032, 0.0, cz, 0.007, 0.084, 0.014)
		}
		// Top/bottom bridge yoke over the rails.
		fr.box(mats.gunmetal, 0, 0.046, cz, 0.056, 0.010, 0.018)
		fr.box(mats.gunmetal, 0, -0.046, cz, 0.056, 0.010, 0.018)
		// Glowing cyan ring segment between rails at each coil station.
		fr.box(mats.emissive, 0, 0.0, cz, 0.036, 0.020, 0.008)
	}

	// Split-Prong Electromagnetic Muzzle Flux Shroud (z: +0.91 .. +0.98).
	for _, ySign := range []float64{-1, 1} {
		fr.chamferBox(mats.gunmetal, 0, ySign*0.038, 0.945, 0.052, 0.026, 0.070, 0.005)
	}
	for _, side := range []float64{-1, 1} {
		fr.box(mats.titanium, side*0.026, 0.0, 0.940, 0.010, 0.090, 0.032)
		fr.box(mats.emissive, side*0.020, 0.0, 0.962, 0.005, 0.042, 0.012)
	}

	// 5. Angular Sci-Fi Railgun Optic Scope (mounted on upper rail, z: -0.14 .. +0.20).
	// Dual scope mounting rings/risers.
	for _, mz := range []float64{-0.06, 0.09} {
		fr.box(mats.gunmetal, 0, 0.082, mz, 0.038, 0.032, 0.026)
		fr.box(mats.titanium, 0, 0.076, mz, 0.044, 0.010, 0.018)
	}
	// Main angular scope body.
	fr.chamferBox(mats.gunmetal, 0, 0.114, 0.025, 0.052, 0.052, 0.25, 0.010)
	// Stepped objective sun-hood (front) & eyepiece (rear).
	fr.chamferBox(mats.gunmetal, 0, 0.116, 0.175, 0.062, 0.060, 0.075, 0.012)
	fr.cylZ(mats.polymer, 0, 0.114, -0.145, -0.095, 0.022, 0.025, 14)
	// Front & rear recessed optic lenses.
	fr.cylZ(mats.optic, 0, 0.116, 0.205, 0.214, 0.024, 0.024, 14)
	fr.cylZ(mats.optic, 0, 0.114, -0.149, -0.142, 0.019, 0.019, 14)
	// Elevation & windage adjustment turrets.
	mats.titanium.addFrustum(fr.pt(0, 0.140, 0.02), fr.pt(0, 0.158, 0.02), 0.013, 0.012, 12)
	mats.titanium.addFrustum(fr.pt(0.026, 0.114, 0.02), fr.pt(0.044, 0.114, 0.02), 0.012, 0.011, 12)
	// Scope top rangefinder status strip.
	fr.box(mats.emissive, 0, 0.142, 0.09, 0.014, 0.005, 0.042)

	// 6. Forward Folding Bipod (mounted under handguard at z = +0.44, feet grounded at y = 0).
	fr.box(mats.gunmetal, 0, -0.052, 0.44, 0.048, 0.026, 0.052)
	for _, side := range []float64{-1, 1} {
		legTop := fr.pt(side*0.024, -0.060, 0.44)
		legMid := fr.pt(side*0.068, -0.148, 0.465)
		legBot := fr.pt(side*0.105, -0.225, 0.485)
		// Upper leg tube & spring collar.
		mats.titanium.addStrut(legTop, legMid, 0.009, 10)
		mats.gunmetal.addStrut(legTop.add(legMid.sub(legTop).mul(0.25)), legTop.add(legMid.sub(legTop).mul(0.55)), 0.012, 10)
		// Lower telescoping leg tube.
		mats.titanium.addStrut(legMid, legBot, 0.007, 10)
		// Rubberized bipod foot pad.
		mats.polymer.addBox(legBot.x, legBot.y-0.005, legBot.z, 0.028, 0.016, 0.036)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Orbital / Warship Deck Electromagnetic Railgun Turret
// -----------------------------------------------------------------------------

func mrlgBuildNaval(cfg mrlgNormalizedOpts, rng *mrlgRNG, mats *mrlgMaterials) {
	// Grounded on y = 0.
	// Barbette: y in [0, 0.65], radius ~1.45 m.
	// Stealth turret house: y in [0.65, 2.25], x in [-1.75, 1.75], z in [-2.6, 1.8].
	// Elevated split-rail barrel extends to z ~ +6.2 m.

	// 1. Circular Armored Barbette Deck Mount (y: 0.0 .. 0.68).
	mats.gunmetal.addFrustum(mrlgVec3{0, 0.0, 0}, mrlgVec3{0, 0.14, 0}, 1.62, 1.56, 28)
	mats.gunmetal.addFrustum(mrlgVec3{0, 0.14, 0}, mrlgVec3{0, 0.56, 0}, 1.48, 1.42, 28)
	// Azimuth bearing race ring (titanium).
	mats.titanium.addFrustum(mrlgVec3{0, 0.56, 0}, mrlgVec3{0, 0.68, 0}, 1.46, 1.46, 28)
	mats.titanium.addTorusRing(mrlgVec3{0, 0.62, 0}, mrlgVec3{0, 1, 0}, 1.46, 0.045, 28, 8)
	// Deck mounting bolts around barbette flange.
	boltCount := 16
	for i := 0; i < boltCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(boltCount)
		bx := math.Cos(ang) * 1.54
		bz := math.Sin(ang) * 1.54
		mats.titanium.addFrustum(mrlgVec3{bx, 0.12, bz}, mrlgVec3{bx, 0.18, bz}, 0.045, 0.045, 6)
	}
	// Armored barbette maintenance hatch on rear (-Z).
	mats.titanium.addBox(0, 0.34, -1.46, 0.56, 0.34, 0.08)
	mats.polymer.addBox(0, 0.34, -1.51, 0.44, 0.24, 0.03)

	// 2. Sloped Stealth Turret Housing (y: 0.68 .. 2.25).
	// Lower armored hull base (trapezoid stealth profile: wider at bottom, sloped inward toward roof).
	mats.gunmetal.addTrapezoidPrism(
		mrlgVec3{0, 0.68, -0.35},
		3.45, 4.30, // bottom width, depth
		2.65, 3.60, // top width, depth
		1.15, // height -> y = 1.83
	)
	// Upper stealth cap / roof penthouse (y: 1.83 .. 2.22).
	mats.gunmetal.addTrapezoidPrism(
		mrlgVec3{0, 1.83, -0.55},
		2.50, 3.25,
		1.85, 2.55,
		0.40,
	)
	// Rear capacitor bustle extension (z: -2.85 .. -1.95).
	mats.gunmetal.addChamferedOrientedBox(
		mrlgVec3{0, 1.38, -2.42},
		mrlgVec3{1, 0, 0}, mrlgVec3{0, 1, 0}, mrlgVec3{0, 0, 1},
		1.18, 0.46, 0.48, 0.12,
	)
	// Side armor cheek sponsons & cooling radiator grilles.
	louverJitter := (rng.float64() - 0.5) * 0.04
	for _, side := range []float64{-1, 1} {
		// Sponson cheek block.
		mats.gunmetal.addChamferedOrientedBox(
			mrlgVec3{side * 1.56, 1.18, -0.70},
			mrlgVec3{1, 0, 0}, mrlgVec3{0, 1, 0}, mrlgVec3{0, 0, 1},
			0.24, 0.34, 1.25, 0.06,
		)
		// Titanium cooling louvers along turret flanks.
		for k := 0; k < 6; k++ {
			lz := -1.55 + float64(k)*0.34 + louverJitter
			mats.titanium.addBox(side*1.78, 1.18, lz, 0.06, 0.40, 0.14)
		}
		// Emissive cyan capacitor status vents on rear bustle sides.
		for k := 0; k < 3; k++ {
			vz := -2.65 + float64(k)*0.24
			mats.emissive.addBox(side*1.20, 1.44, vz, 0.04, 0.18, 0.10)
		}
		// External armored power busbar conduits from bustle to trunnion.
		mats.copper.addStrut(mrlgVec3{side * 1.15, 1.66, -2.20}, mrlgVec3{side * 0.92, 1.72, 0.70}, 0.075, 10)
		for clamp := 0; clamp < 4; clamp++ {
			t := 0.15 + float64(clamp)*0.23
			cx := side * (1.15 + t*(0.92-1.15))
			cy := 1.66 + t*(1.72-1.66)
			cz := -2.20 + t*(0.70+2.20)
			mats.titanium.addBox(cx, cy, cz, 0.20, 0.20, 0.12)
		}
	}

	// Roof Fire-Control Sensor Pod & Radar Mast (y: 2.22 .. 3.05).
	mats.gunmetal.addChamferedOrientedBox(
		mrlgVec3{0.58, 2.42, -0.35},
		mrlgVec3{1, 0, 0}, mrlgVec3{0, 1, 0}, mrlgVec3{0, 0, 1},
		0.32, 0.22, 0.36, 0.05,
	)
	mats.optic.addBox(0.58, 2.44, 0.02, 0.38, 0.20, 0.04)
	mats.emissive.addBox(0.58, 2.58, 0.01, 0.22, 0.04, 0.04)
	// Rear comms/sensor mast.
	mats.titanium.addStrut(mrlgVec3{-0.65, 2.20, -1.25}, mrlgVec3{-0.65, 3.05, -1.35}, 0.055, 8)
	mats.gunmetal.addBox(-0.65, 2.92, -1.33, 0.42, 0.12, 0.18)

	// 3. Trunnion Recoil Housing & Elevated Split-Rail Naval Barrel.
	trunnion := mrlgVec3{0, 1.48, 0.95}
	fr := mrlgPitchFrame(trunnion, cfg.elevation)

	// Armored gun mantlet & trunnion drum.
	mats.titanium.addFrustum(mrlgVec3{-0.88, 1.48, 0.95}, mrlgVec3{0.88, 1.48, 0.95}, 0.38, 0.38, 16)
	fr.chamferBox(mats.gunmetal, 0, 0, 0.55, 1.16, 0.92, 1.35, 0.10)
	// Twin hydraulic recoil recuperator cylinders under mantlet.
	for _, side := range []float64{-1, 1} {
		fr.cylZ(mats.titanium, side*0.42, -0.32, 0.20, 1.85, 0.12, 0.11, 12)
		fr.cylZ(mats.gunmetal, side*0.42, -0.32, 0.20, 1.20, 0.16, 0.15, 12)
	}

	// Massive Elongated Split-Rail Barrel (z: 1.15 .. 5.25 in local barrel frame).
	bStart := 1.15
	bEnd := 5.25
	bLen := bEnd - bStart
	bMid := (bStart + bEnd) * 0.5
	railYOff := 0.24

	// Upper & lower structural titanium/gunmetal rails + inner copper accelerator bars.
	for _, ySign := range []float64{-1, 1} {
		// Heavy chamfered gunmetal outer rail beam.
		fr.chamferBox(mats.gunmetal, 0, ySign*(railYOff+0.12), bMid, 0.58, 0.24, bLen, 0.04)
		// Machined titanium inner rail liner.
		fr.box(mats.titanium, 0, ySign*(railYOff-0.02), bMid, 0.46, 0.09, bLen-0.06)
		// Exposed copper electromagnetic conduction bar facing projectile channel.
		fr.box(mats.copper, 0, ySign*(railYOff-0.08), bMid, 0.34, 0.06, bLen-0.12)
	}

	// Glowing cyan plasma-bus charge strips running along the inner bore walls.
	for _, side := range []float64{-1, 1} {
		fr.box(mats.emissive, side*0.21, 0.0, bMid, 0.04, 0.14, bLen-0.18)
	}

	// Electromagnetic Accelerator Coil Yokes & Cooling Radiator Fins along barrel.
	coilStart := 1.38
	coilEnd := 4.92
	for i := 0; i < cfg.coils; i++ {
		t := 0.5
		if cfg.coils > 1 {
			t = float64(i) / float64(cfg.coils-1)
		}
		cz := coilStart + t*(coilEnd-coilStart)
		// Taper width slightly toward muzzle.
		wScale := 1.0 - 0.16*t
		// Copper induction winding blocks on left & right of rail gap.
		for _, side := range []float64{-1, 1} {
			fr.chamferBox(mats.copper, side*0.30*wScale, 0.0, cz, 0.13, 0.62, 0.16, 0.02)
			// Swept titanium radiator cooling fins flanking each coil.
			fr.box(mats.titanium, side*0.44*wScale, 0.0, cz, 0.18, 0.52*wScale, 0.05)
		}
		// Top & bottom armored yoke straps.
		fr.box(mats.titanium, 0, 0.48, cz, 0.64*wScale, 0.08, 0.14)
		fr.box(mats.titanium, 0, -0.48, cz, 0.64*wScale, 0.08, 0.14)
		// Emissive cyan induction pulse ring inside gap.
		fr.box(mats.emissive, 0, 0.0, cz, 0.40*wScale, 0.20, 0.05)
	}

	// Armored Muzzle Accelerator Frame (z: 5.15 .. 5.55).
	for _, ySign := range []float64{-1, 1} {
		fr.chamferBox(mats.gunmetal, 0, ySign*0.34, 5.34, 0.62, 0.22, 0.42, 0.04)
	}
	for _, side := range []float64{-1, 1} {
		fr.box(mats.titanium, side*0.30, 0.0, 5.30, 0.10, 0.80, 0.24)
		fr.box(mats.emissive, side*0.24, 0.0, 5.48, 0.04, 0.36, 0.08)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Heavy Squad Anti-Armor Railcannon on Braced 3-Leg Tripod
// -----------------------------------------------------------------------------

func mrlgBuildTripod(cfg mrlgNormalizedOpts, rng *mrlgRNG, mats *mrlgMaterials) {
	// Grounded on y = 0.
	// Tripod pintle hub at (0, 0.88, -0.08).
	// Three splayed legs (2 forward wide-stance, 1 rear trail leg) grounded at y = 0.
	// Heavy split-rail cannon pivoted at (0, 1.04, -0.06), elevated by cfg.elevation.

	hub := mrlgVec3{0, 0.84, -0.08}

	// 1. Braced 3-Leg Heavy Tripod Mount.
	// Central pintle hub & traverse bearing drum.
	mats.gunmetal.addFrustum(mrlgVec3{0, 0.72, -0.08}, mrlgVec3{0, 0.92, -0.08}, 0.14, 0.12, 16)
	mats.titanium.addFrustum(mrlgVec3{0, 0.92, -0.08}, mrlgVec3{0, 0.98, -0.08}, 0.13, 0.11, 16)

	// Three leg endpoints grounded on y = 0.025 (with spade foot pads reaching y = 0).
	legFeet := []mrlgVec3{
		{-0.68, 0.025, 0.56}, // front-left leg
		{0.68, 0.025, 0.56},  // front-right leg
		{0.00, 0.025, -0.84}, // rear trail leg
	}
	braceNodes := make([]mrlgVec3, 3)
	centerRing := mrlgVec3{0, 0.36, -0.08}
	mats.gunmetal.addFrustum(mrlgVec3{0, 0.31, -0.08}, mrlgVec3{0, 0.41, -0.08}, 0.11, 0.11, 14)

	for i, foot := range legFeet {
		dir := foot.sub(hub)
		topAnchor := hub.add(dir.norm().mul(0.10))
		midPt := hub.add(dir.mul(0.55))
		braceNodes[i] = hub.add(dir.mul(0.58))

		// Upper heavy gunmetal leg sleeve.
		mats.gunmetal.addStrut(topAnchor, midPt, 0.040, 10)
		// Locking collar at telescoping joint.
		collarA := hub.add(dir.mul(0.50))
		collarB := hub.add(dir.mul(0.60))
		mats.titanium.addStrut(collarA, collarB, 0.050, 10)
		// Lower titanium telescoping leg tube.
		mats.titanium.addStrut(midPt, foot, 0.030, 10)
		// Armored spade foot pad grounded at y = 0.
		mats.polymer.addBox(foot.x, 0.018, foot.z, 0.14, 0.036, 0.16)
		mats.gunmetal.addBox(foot.x, 0.044, foot.z, 0.10, 0.026, 0.12)
		// Internal radial brace strut to center tension ring.
		mats.titanium.addStrut(centerRing, braceNodes[i], 0.020, 8)
	}
	// Outer triangular tie-braces between the 3 legs for rock-solid anti-recoil stance.
	for i := 0; i < 3; i++ {
		j := (i + 1) % 3
		mats.gunmetal.addStrut(braceNodes[i], braceNodes[j], 0.016, 8)
	}

	// Traverse U-Yoke & Trunnion Cheek Plates (y: 0.96 .. 1.12).
	trunnion := mrlgVec3{0, 1.04, -0.06}
	mats.gunmetal.addBox(0, 0.97, -0.06, 0.32, 0.045, 0.22)
	for _, side := range []float64{-1, 1} {
		mats.gunmetal.addBox(side*0.145, 1.04, -0.06, 0.036, 0.16, 0.20)
		mats.titanium.addFrustum(
			mrlgVec3{side * 0.16, 1.04, -0.06},
			mrlgVec3{side * 0.19, 1.04, -0.06},
			0.048, 0.048, 12,
		)
	}

	// Elevation Screw Jack & Spoked Handwheel (right flank).
	mats.titanium.addStrut(mrlgVec3{0.08, 0.92, -0.22}, mrlgVec3{0.08, 1.00, -0.26}, 0.018, 10)
	hwCenter := mrlgVec3{0.23, 0.97, -0.18}
	mats.titanium.addStrut(mrlgVec3{0.14, 0.97, -0.18}, hwCenter, 0.018, 10)
	mats.gunmetal.addTorusRing(hwCenter, mrlgVec3{1, 0, 0}, 0.085, 0.012, 18, 8)
	for s := 0; s < 4; s++ {
		ang := float64(s) * math.Pi * 0.5
		rimPt := hwCenter.add(mrlgVec3{0, math.Cos(ang) * 0.082, math.Sin(ang) * 0.082})
		mats.titanium.addStrut(hwCenter, rimPt, 0.008, 6)
	}
	// Handwheel crank knob.
	mats.polymer.addFrustum(
		hwCenter.add(mrlgVec3{0.0, 0.082, 0}),
		hwCenter.add(mrlgVec3{0.045, 0.082, 0}),
		0.012, 0.014, 8,
	)

	// 2. Elevated Heavy Railcannon Receiver & Breech Assembly.
	fr := mrlgPitchFrame(trunnion, cfg.elevation)

	// Main heavy armored breech / receiver block (z: -0.44 .. +0.34).
	fr.chamferBox(mats.gunmetal, 0, 0.04, -0.05, 0.24, 0.24, 0.78, 0.024)
	// Top armored spine & cooling rib plates.
	fr.box(mats.titanium, 0, 0.172, -0.02, 0.15, 0.032, 0.68)
	ribShift := (rng.float64() - 0.5) * 0.015
	for k := 0; k < 5; k++ {
		rz := -0.26 + float64(k)*0.11 + ribShift
		fr.box(mats.gunmetal, 0, 0.194, rz, 0.13, 0.018, 0.042)
	}

	// Rear Dual Spade-Grip Handles & Thumb Trigger Bar (z: -0.58 .. -0.42).
	fr.box(mats.titanium, 0, 0.04, -0.46, 0.22, 0.036, 0.045)
	for _, side := range []float64{-1, 1} {
		// Upper & lower horizontal grip brackets.
		fr.box(mats.titanium, side*0.105, 0.11, -0.50, 0.024, 0.024, 0.12)
		fr.box(mats.titanium, side*0.105, -0.03, -0.50, 0.024, 0.024, 0.12)
		// Vertical dark-polymer spade grip cylinder.
		mats.polymer.addStrut(fr.pt(side*0.105, -0.03, -0.55), fr.pt(side*0.105, 0.11, -0.55), 0.018, 10)
	}
	// Center thumb-trigger paddle.
	fr.box(mats.copper, 0, 0.05, -0.52, 0.06, 0.042, 0.016)

	// 3. Dual Side-Mounted Capacitor Battery Packs (bolted to receiver flanks).
	for _, side := range []float64{-1, 1} {
		// Mounting pylon.
		fr.box(mats.titanium, side*0.15, 0.03, -0.10, 0.08, 0.12, 0.26)
		// Armored cylindrical/chamfered capacitor battery pod.
		fr.chamferBox(mats.gunmetal, side*0.23, 0.03, -0.10, 0.12, 0.17, 0.44, 0.022)
		// Exposed copper terminal caps fore and aft.
		fr.cylZ(mats.copper, side*0.23, 0.03, 0.11, 0.17, 0.042, 0.036, 12)
		fr.cylZ(mats.copper, side*0.23, 0.03, -0.36, -0.31, 0.042, 0.042, 12)
		// Copper power busbar conduit from capacitor pack forward into the rail breech.
		mats.copper.addStrut(fr.pt(side*0.23, 0.03, 0.16), fr.pt(side*0.12, 0.04, 0.34), 0.018, 10)
		// Glowing cyan charge-level indicator strips on outer face of each battery pack.
		for seg := 0; seg < 4; seg++ {
			sz := -0.24 + float64(seg)*0.092
			fr.box(mats.emissive, side*0.294, 0.04, sz, 0.008, 0.052, 0.056)
		}
		// Cooling fins on bottom of battery pack.
		for fin := 0; fin < 4; fin++ {
			fz := -0.22 + float64(fin)*0.08
			fr.box(mats.titanium, side*0.23, -0.068, fz, 0.09, 0.028, 0.024)
		}
	}

	// 4. Twin Heavy Parallel Anti-Armor Accelerator Rails (z: +0.32 .. +1.50).
	rStart := 0.32
	rEnd := 1.50
	rLen := rEnd - rStart
	rMid := (rStart + rEnd) * 0.5
	boreY := 0.04
	railHalfGap := 0.068

	for _, ySign := range []float64{-1, 1} {
		// Titanium structural rail beam.
		fr.chamferBox(mats.titanium, 0, boreY+ySign*(railHalfGap+0.030), rMid, 0.12, 0.056, rLen, 0.010)
		// Gunmetal outer reinforcing spine.
		fr.box(mats.gunmetal, 0, boreY+ySign*(railHalfGap+0.064), rMid-0.08, 0.08, 0.022, rLen-0.18)
		// Inner copper accelerator contact face.
		fr.box(mats.copper, 0, boreY+ySign*(railHalfGap-0.004), rMid, 0.082, 0.018, rLen-0.04)
	}

	// Emissive cyan induction strips lining the rail gap.
	for _, side := range []float64{-1, 1} {
		fr.box(mats.emissive, side*0.046, boreY, rMid, 0.012, 0.036, rLen-0.08)
	}

	// Copper Accelerator Coil Rings & Armored Shroud Brackets.
	cStart := 0.40
	cEnd := 1.40
	for i := 0; i < cfg.coils; i++ {
		t := 0.5
		if cfg.coils > 1 {
			t = float64(i) / float64(cfg.coils-1)
		}
		cz := cStart + t*(cEnd-cStart)
		for _, side := range []float64{-1, 1} {
			fr.chamferBox(mats.copper, side*0.072, boreY, cz, 0.032, 0.175, 0.052, 0.006)
			fr.box(mats.titanium, side*0.094, boreY, cz, 0.018, 0.195, 0.026)
		}
		fr.box(mats.gunmetal, 0, boreY+0.118, cz, 0.165, 0.024, 0.038)
		fr.box(mats.gunmetal, 0, boreY-0.118, cz, 0.165, 0.024, 0.038)
		fr.box(mats.emissive, 0, boreY, cz, 0.10, 0.052, 0.018)
	}

	// Wide Flared Muzzle Stabilizer / Flux Shroud (z: 1.46 .. 1.60).
	for _, ySign := range []float64{-1, 1} {
		fr.chamferBox(mats.gunmetal, 0, boreY+ySign*0.095, 1.53, 0.16, 0.056, 0.15, 0.010)
	}
	for _, side := range []float64{-1, 1} {
		fr.box(mats.titanium, side*0.078, boreY, 1.52, 0.026, 0.22, 0.076)
		fr.box(mats.emissive, side*0.062, boreY, 1.58, 0.012, 0.10, 0.024)
	}

	// 5. Top-Left Laser Rangefinder & Ballistic Targeting Unit.
	// Mounting bracket arm.
	fr.box(mats.titanium, -0.11, 0.19, 0.08, 0.10, 0.045, 0.14)
	// Rangefinder armored housing.
	fr.chamferBox(mats.gunmetal, -0.14, 0.255, 0.12, 0.13, 0.11, 0.28, 0.016)
	// Front sun-hood & dual optics (main dark optic + cyan laser rangefinder emitter).
	fr.box(mats.gunmetal, -0.14, 0.285, 0.28, 0.13, 0.025, 0.07)
	fr.cylZ(mats.optic, -0.165, 0.255, 0.255, 0.272, 0.032, 0.032, 14)
	fr.cylZ(mats.emissive, -0.105, 0.255, 0.255, 0.272, 0.016, 0.016, 12)
	// Rear digital viewfinder eyepiece.
	fr.cylZ(mats.polymer, -0.14, 0.255, -0.06, -0.015, 0.028, 0.032, 12)
	fr.cylZ(mats.optic, -0.14, 0.255, -0.064, -0.056, 0.022, 0.022, 12)
	// Data cable from rangefinder down into receiver.
	mats.polymer.addStrut(fr.pt(-0.14, 0.20, 0.00), fr.pt(-0.10, 0.15, -0.06), 0.012, 8)
}

// -----------------------------------------------------------------------------
// Geometry & Math Helpers (mrlg-prefixed)
// -----------------------------------------------------------------------------

type mrlgVec3 struct {
	x, y, z float64
}

func (v mrlgVec3) add(o mrlgVec3) mrlgVec3 { return mrlgVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mrlgVec3) sub(o mrlgVec3) mrlgVec3 { return mrlgVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mrlgVec3) mul(s float64) mrlgVec3  { return mrlgVec3{v.x * s, v.y * s, v.z * s} }
func (v mrlgVec3) dot(o mrlgVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mrlgVec3) cross(o mrlgVec3) mrlgVec3 {
	return mrlgVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mrlgVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mrlgVec3) norm() mrlgVec3 {
	l := v.len()
	if l < 1e-12 {
		return mrlgVec3{0, 1, 0}
	}
	return mrlgVec3{v.x / l, v.y / l, v.z / l}
}

type mrlgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mrlgSubmesh) addVertex(p, n mrlgVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mrlgSubmesh) addTri(a, b, c mrlgVec3, uvScale float64) {
	ab := b.sub(a)
	ac := c.sub(a)
	n := ab.cross(ac)
	if n.len() < 1e-10 {
		return
	}
	n = n.norm()
	t := ab.norm()
	bt := n.cross(t).norm()

	i0 := m.addVertex(a, n, 0, 0)
	i1 := m.addVertex(b, n, ab.dot(t)*uvScale, ab.dot(bt)*uvScale)
	i2 := m.addVertex(c, n, ac.dot(t)*uvScale, ac.dot(bt)*uvScale)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mrlgSubmesh) addQuad(a, b, c, d mrlgVec3, uvScale float64) {
	ab := b.sub(a)
	ac := c.sub(a)
	ad := d.sub(a)
	n := ab.cross(ac)
	if n.len() < 1e-10 {
		n = ac.cross(ad)
	}
	if n.len() < 1e-10 {
		return
	}
	n = n.norm()
	t := ab.norm()
	if ab.len() < 1e-10 {
		t = ad.norm()
	}
	bt := n.cross(t).norm()

	i0 := m.addVertex(a, n, 0, 0)
	i1 := m.addVertex(b, n, ab.dot(t)*uvScale, ab.dot(bt)*uvScale)
	i2 := m.addVertex(c, n, ac.dot(t)*uvScale, ac.dot(bt)*uvScale)
	i3 := m.addVertex(d, n, ad.dot(t)*uvScale, ad.dot(bt)*uvScale)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mrlgSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mrlgVec3{cx, cy, cz},
		mrlgVec3{1, 0, 0},
		mrlgVec3{0, 1, 0},
		mrlgVec3{0, 0, 1},
		sx*0.5, sy*0.5, sz*0.5,
	)
}

func (m *mrlgSubmesh) addOrientedBox(center, right, up, fwd mrlgVec3, hx, hy, hz float64) {
	r := right.mul(hx)
	u := up.mul(hy)
	f := fwd.mul(hz)

	p000 := center.sub(r).sub(u).sub(f)
	p100 := center.add(r).sub(u).sub(f)
	p110 := center.add(r).add(u).sub(f)
	p010 := center.sub(r).add(u).sub(f)

	p001 := center.sub(r).sub(u).add(f)
	p101 := center.add(r).sub(u).add(f)
	p111 := center.add(r).add(u).add(f)
	p011 := center.sub(r).add(u).add(f)

	// +Z front, -Z back, +X right, -X left, +Y top, -Y bottom (all CCW outward).
	m.addQuad(p001, p101, p111, p011, 1.0)
	m.addQuad(p100, p000, p010, p110, 1.0)
	m.addQuad(p101, p100, p110, p111, 1.0)
	m.addQuad(p000, p001, p011, p010, 1.0)
	m.addQuad(p011, p111, p110, p010, 1.0)
	m.addQuad(p000, p100, p101, p001, 1.0)
}

// addChamferedOrientedBox builds an extruded octagon-profiled box along fwd,
// giving crisp beveled top/bottom/side edges characteristic of sci-fi hardware.
func (m *mrlgSubmesh) addChamferedOrientedBox(center, right, up, fwd mrlgVec3, hx, hy, hz, bevel float64) {
	b := bevel
	if b > hx*0.45 {
		b = hx * 0.45
	}
	if b > hy*0.45 {
		b = hy * 0.45
	}
	if b <= 1e-6 {
		m.addOrientedBox(center, right, up, fwd, hx, hy, hz)
		return
	}

	// 8 CCW profile points in (right, up) plane.
	pts := [8][2]float64{
		{hx - b, -hy},
		{hx, -hy + b},
		{hx, hy - b},
		{hx - b, hy},
		{-hx + b, hy},
		{-hx, hy - b},
		{-hx, -hy + b},
		{-hx + b, -hy},
	}

	cBack := center.sub(fwd.mul(hz))
	cFront := center.add(fwd.mul(hz))
	var backRing, frontRing [8]mrlgVec3
	for i, pt := range pts {
		off := right.mul(pt[0]).add(up.mul(pt[1]))
		backRing[i] = cBack.add(off)
		frontRing[i] = cFront.add(off)
	}

	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		// Outward side quad.
		m.addQuad(backRing[i], backRing[j], frontRing[j], frontRing[i], 1.0)
		// Front cap (+fwd outward) & back cap (-fwd outward).
		m.addTri(cFront, frontRing[i], frontRing[j], 1.0)
		m.addTri(cBack, backRing[j], backRing[i], 1.0)
	}
}

// addTrapezoidPrism creates a vertical frustum/prism with rectangular bottom and top faces
// centered horizontally at baseCenter, extending +height along +Y.
func (m *mrlgSubmesh) addTrapezoidPrism(baseCenter mrlgVec3, botW, botD, topW, topD, height float64) {
	bw, bd := botW*0.5, botD*0.5
	tw, td := topW*0.5, topD*0.5
	y0 := baseCenter.y
	y1 := baseCenter.y + height
	cx, cz := baseCenter.x, baseCenter.z

	b00 := mrlgVec3{cx - bw, y0, cz - bd}
	b10 := mrlgVec3{cx + bw, y0, cz - bd}
	b11 := mrlgVec3{cx + bw, y0, cz + bd}
	b01 := mrlgVec3{cx - bw, y0, cz + bd}

	t00 := mrlgVec3{cx - tw, y1, cz - td}
	t10 := mrlgVec3{cx + tw, y1, cz - td}
	t11 := mrlgVec3{cx + tw, y1, cz + td}
	t01 := mrlgVec3{cx - tw, y1, cz + td}

	// Bottom (-Y), Top (+Y), Front (+Z), Back (-Z), Right (+X), Left (-X) — all CCW outward.
	m.addQuad(b00, b10, b11, b01, 0.5)
	m.addQuad(t01, t11, t10, t00, 0.5)
	m.addQuad(b01, b11, t11, t01, 0.5)
	m.addQuad(b10, b00, t00, t10, 0.5)
	m.addQuad(b11, b10, t10, t11, 0.5)
	m.addQuad(b00, b01, t01, t00, 0.5)
}

func (m *mrlgSubmesh) addStrut(a, b mrlgVec3, radius float64, sides int) {
	m.addFrustum(a, b, radius, radius, sides)
}

func (m *mrlgSubmesh) addFrustum(a, b mrlgVec3, rA, rB float64, sides int) {
	dir := b.sub(a)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	if sides < 4 {
		sides = 4
	}
	axis := dir.mul(1.0 / length)
	ref := mrlgVec3{0, 1, 0}
	if math.Abs(axis.dot(ref)) > 0.92 {
		ref = mrlgVec3{1, 0, 0}
	}
	uVec := ref.cross(axis).norm()
	vVec := axis.cross(uVec).norm()

	ringA := make([]mrlgVec3, sides)
	ringB := make([]mrlgVec3, sides)
	for i := 0; i < sides; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(sides)
		c, s := math.Cos(ang), math.Sin(ang)
		radDir := uVec.mul(c).add(vVec.mul(s))
		ringA[i] = a.add(radDir.mul(rA))
		ringB[i] = b.add(radDir.mul(rB))
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		m.addQuad(ringA[i], ringA[j], ringB[j], ringB[i], 1.0)
		m.addTri(a, ringA[j], ringA[i], 1.0)
		m.addTri(b, ringB[i], ringB[j], 1.0)
	}
}

func (m *mrlgSubmesh) addTorusRing(center, normal mrlgVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	n := normal.norm()
	ref := mrlgVec3{0, 1, 0}
	if math.Abs(n.dot(ref)) > 0.92 {
		ref = mrlgVec3{1, 0, 0}
	}
	uVec := ref.cross(n).norm()
	vVec := n.cross(uVec).norm()

	ring := func(i, j int) mrlgVec3 {
		theta := 2.0 * math.Pi * float64(i%majorSegs) / float64(majorSegs)
		phi := 2.0 * math.Pi * float64(j%minorSegs) / float64(minorSegs)
		radDir := uVec.mul(math.Cos(theta)).add(vVec.mul(math.Sin(theta)))
		cPt := center.add(radDir.mul(majorR))
		return cPt.add(radDir.mul(math.Cos(phi) * minorR)).add(n.mul(math.Sin(phi) * minorR))
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			p00 := ring(i, j)
			p10 := ring(i+1, j)
			p11 := ring(i+1, j+1)
			p01 := ring(i, j+1)
			m.addQuad(p00, p10, p11, p01, 4.0)
		}
	}
}

func mrlgFitToTargetDims(subs []*mrlgSubmesh, cfg mrlgNormalizedOpts, raw mrlgOptions) {
	if raw.width == 0 && raw.depth == 0 && raw.height == 0 {
		return
	}
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, s := range subs {
		for _, p := range s.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	if curW < 1e-6 || curH < 1e-6 || curD < 1e-6 {
		return
	}
	sx, sy, sz := 1.0, 1.0, 1.0
	if raw.width > 0 {
		sx = cfg.width / curW
	}
	if raw.height > 0 {
		sy = cfg.height / curH
	}
	if raw.depth > 0 {
		sz = cfg.depth / curD
	}
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].X = float32(float64(s.positions[i].X) * sx)
			s.positions[i].Y = float32(float64(s.positions[i].Y) * sy)
			s.positions[i].Z = float32(float64(s.positions[i].Z) * sz)
			// Transform normal by inverse-transpose of diagonal scale matrix and re-normalize.
			nx := float64(s.normals[i].X) / sx
			ny := float64(s.normals[i].Y) / sy
			nz := float64(s.normals[i].Z) / sz
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l > 1e-12 {
				s.normals[i] = math3d.Vec3{
					X: float32(nx / l),
					Y: float32(ny / l),
					Z: float32(nz / l),
				}
			}
		}
	}
}

func mrlgGroundAll(subs []*mrlgSubmesh) {
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
			if s.positions[i].Y < 0 && s.positions[i].Y > -1e-5 {
				s.positions[i].Y = 0
			}
		}
	}
}

func mrlgMakeMaterial(name string, rgb [3]float64, roughness, metallic float32) scenemodel.Material {
	return scenemodel.Material{
		Name: name,
		BaseColor: math3d.Vec4{
			X: float32(rgb[0]),
			Y: float32(rgb[1]),
			Z: float32(rgb[2]),
			W: 1.0,
		},
		Roughness: roughness,
		Metallic:  metallic,
	}
}

func mrlgMustHexRGBLinear(hex string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mrlgSRGBToLinear(float64(r) / 255.0),
		mrlgSRGBToLinear(float64(g) / 255.0),
		mrlgSRGBToLinear(float64(b) / 255.0),
	}
}

func mrlgSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mrlgIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrlgRound4(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*10000) / 10000
}

func mrlgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = mrlgRound4(v[i])
	}
	return v
}

// mrlgRNG is a deterministic splitmix64 PRNG.
type mrlgRNG struct {
	state uint64
}

func mrlgNewRNG(seed int64) *mrlgRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mrlgRNG{state: s}
}

func (r *mrlgRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrlgRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func mrlgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mrlg-*.tmp")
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
