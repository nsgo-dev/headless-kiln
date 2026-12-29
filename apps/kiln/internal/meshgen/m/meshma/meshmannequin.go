package meshma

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshmannequinCommand = &clikit.Command{
	Name:    "meshmannequin",
	Summary: "Generate procedural fashion, tailor, artist, crash-test, horror, and cyber mannequin GLBs",
	Define:  mmnqDefine,
}

const (
	mmnqDefaultPreset = "fashion"
	mmnqDefaultScale  = 1.0
	mmnqDefaultStand  = true
	mmnqDefaultSeed   = int64(1)
	mmnqNormalEps     = 1e-12
)

type mmnqOptions struct {
	Preset string
	Scale  float64
	Pose   string
	Stand  bool
	Finish string
	Seed   int64
}

type mmnqReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Pose      string     `json:"pose"`
	Stand     bool       `json:"stand"`
	Finish    string     `json:"finish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmnqResult struct {
	clikit.Result
	mmnqReport
}

func mmnqDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		pose    string
		stand   bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mmnqDefaultPreset, "mannequin `style`: fashion, tailor, artist, crashtest, horror, or cyber")
	fs.Float64Var(&scale, "scale", mmnqDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.StringVar(&pose, "pose", "", "mannequin `pose`: neutral, contrapposto, action, or seated (empty uses style default)")
	fs.BoolVar(&stand, "stand", mmnqDefaultStand, "include circular glass/wood display plinth or tripod pedestal")
	fs.StringVar(&finish, "finish", "", "surface `finish`: white, linen, wood, yellow, chrome, or weathered (empty uses style default)")
	fs.Int64Var(&seed, "seed", mmnqDefaultSeed, "deterministic PRNG `seed` for pose, crack, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mannequin takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mannequin needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "fashion", "tailor", "artist", "crashtest", "horror", "cyber":
		default:
			return clikit.Usagef("-style must be fashion, tailor, artist, crashtest, horror, or cyber, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		pose = strings.ToLower(strings.TrimSpace(pose))
		if pose != "" {
			switch pose {
			case "neutral", "contrapposto", "action", "seated":
			default:
				return clikit.Usagef("-pose must be neutral, contrapposto, action, or seated, got %q", pose)
			}
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "white", "linen", "wood", "yellow", "chrome", "weathered":
			default:
				return clikit.Usagef("-finish must be white, linen, wood, yellow, chrome, or weathered, got %q", finish)
			}
		}

		opts := mmnqOptions{
			Preset: preset,
			Scale:  scale,
			Pose:   pose,
			Stand:  stand,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mmnqWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmnqResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmannequin"},
			mmnqReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, pose=%s, finish=%s, stand=%t, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Pose, rep.Finish, rep.Stand, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Preset & Finish Specifications
// -----------------------------------------------------------------------------

type mmnqFinishSpec struct {
	hex       string
	roughness float32
	metallic  float32
}

type mmnqPresetSpec struct {
	defaultPose   string
	defaultFinish string
	secondaryHex  string
	secondaryR    float32
	secondaryM    float32
	metalHex      string
	metalR        float32
	metalM        float32
	plinthHex     string
	plinthR       float32
	plinthM       float32
	plinthAlpha   float32
	plinthGlass   bool
	accentHex     string
	accentR       float32
	accentM       float32
	emissiveHex   string
	emissiveGain  float32
}

func mmnqFinishDefaults(finish string) mmnqFinishSpec {
	switch finish {
	case "linen":
		return mmnqFinishSpec{hex: "#e6dcc6", roughness: 0.86, metallic: 0.00}
	case "wood":
		return mmnqFinishSpec{hex: "#bc8b56", roughness: 0.44, metallic: 0.02}
	case "yellow":
		return mmnqFinishSpec{hex: "#f2c218", roughness: 0.34, metallic: 0.05}
	case "chrome":
		return mmnqFinishSpec{hex: "#d6dce4", roughness: 0.12, metallic: 0.94}
	case "weathered":
		return mmnqFinishSpec{hex: "#c9c2b2", roughness: 0.88, metallic: 0.02}
	default: // white
		return mmnqFinishSpec{hex: "#f2f3f5", roughness: 0.18, metallic: 0.04}
	}
}

func mmnqPresetDefaults(preset string) mmnqPresetSpec {
	switch preset {
	case "tailor":
		return mmnqPresetSpec{
			defaultPose:   "neutral",
			defaultFinish: "linen",
			secondaryHex:  "#4a3020", secondaryR: 0.46, secondaryM: 0.02,
			metalHex: "#caa042", metalR: 0.24, metalM: 0.90,
			plinthHex: "#3b2416", plinthR: 0.48, plinthM: 0.02, plinthAlpha: 1.0, plinthGlass: false,
			accentHex: "#2e241c", accentR: 0.80, accentM: 0.00,
			emissiveHex: "#00e5ff", emissiveGain: 0.0,
		}
	case "artist":
		return mmnqPresetSpec{
			defaultPose:   "action",
			defaultFinish: "wood",
			secondaryHex:  "#7d5330", secondaryR: 0.50, secondaryM: 0.02,
			metalHex: "#c49c48", metalR: 0.28, metalM: 0.88,
			plinthHex: "#633f22", plinthR: 0.46, plinthM: 0.02, plinthAlpha: 1.0, plinthGlass: false,
			accentHex: "#382414", accentR: 0.62, accentM: 0.04,
			emissiveHex: "#00e5ff", emissiveGain: 0.0,
		}
	case "crashtest":
		return mmnqPresetSpec{
			defaultPose:   "neutral",
			defaultFinish: "yellow",
			secondaryHex:  "#22252a", secondaryR: 0.58, secondaryM: 0.12,
			metalHex: "#8e96a0", metalR: 0.34, metalM: 0.84,
			plinthHex: "#343940", plinthR: 0.48, plinthM: 0.62, plinthAlpha: 1.0, plinthGlass: false,
			accentHex: "#141618", accentR: 0.36, accentM: 0.06,
			emissiveHex: "#00e5ff", emissiveGain: 0.0,
		}
	case "horror":
		return mmnqPresetSpec{
			defaultPose:   "contrapposto",
			defaultFinish: "weathered",
			secondaryHex:  "#4a4640", secondaryR: 0.90, secondaryM: 0.04,
			metalHex: "#6e5242", metalR: 0.74, metalM: 0.52,
			plinthHex: "#7b776e", plinthR: 0.86, plinthM: 0.04, plinthAlpha: 1.0, plinthGlass: false,
			accentHex: "#24201c", accentR: 0.92, accentM: 0.02,
			emissiveHex: "#00e5ff", emissiveGain: 0.0,
		}
	case "cyber":
		return mmnqPresetSpec{
			defaultPose:   "action",
			defaultFinish: "chrome",
			secondaryHex:  "#1b2028", secondaryR: 0.32, secondaryM: 0.46,
			metalHex: "#a8b4c4", metalR: 0.20, metalM: 0.92,
			plinthHex: "#284056", plinthR: 0.08, plinthM: 0.12, plinthAlpha: 0.42, plinthGlass: true,
			accentHex: "#12161c", accentR: 0.30, accentM: 0.60,
			emissiveHex: "#1ce8ff", emissiveGain: 2.6,
		}
	default: // fashion
		return mmnqPresetSpec{
			defaultPose:   "contrapposto",
			defaultFinish: "white",
			secondaryHex:  "#d2d5da", secondaryR: 0.32, secondaryM: 0.06,
			metalHex: "#d4dae2", metalR: 0.14, metalM: 0.94,
			plinthHex: "#94b8c8", plinthR: 0.06, plinthM: 0.06, plinthAlpha: 0.36, plinthGlass: true,
			accentHex: "#525860", accentR: 0.40, accentM: 0.42,
			emissiveHex: "#00e5ff", emissiveGain: 0.0,
		}
	}
}

type mmnqNormalized struct {
	preset string
	scale  float64
	pose   string
	stand  bool
	finish string
	seed   int64
	spec   mmnqPresetSpec
	fSpec  mmnqFinishSpec
}

func mmnqNormalize(opts mmnqOptions) (mmnqNormalized, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mmnqDefaultPreset
	}
	switch preset {
	case "fashion", "tailor", "artist", "crashtest", "horror", "cyber":
	default:
		return mmnqNormalized{}, fmt.Errorf("gen mesh mannequin: unsupported style %q", opts.Preset)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = mmnqDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return mmnqNormalized{}, fmt.Errorf("gen mesh mannequin: scale must be finite and > 0, got %v", opts.Scale)
	}

	spec := mmnqPresetDefaults(preset)
	pose := strings.ToLower(strings.TrimSpace(opts.Pose))
	if pose == "" {
		pose = spec.defaultPose
	}
	switch pose {
	case "neutral", "contrapposto", "action", "seated":
	default:
		return mmnqNormalized{}, fmt.Errorf("gen mesh mannequin: unsupported pose %q", opts.Pose)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = spec.defaultFinish
	}
	switch finish {
	case "white", "linen", "wood", "yellow", "chrome", "weathered":
	default:
		return mmnqNormalized{}, fmt.Errorf("gen mesh mannequin: unsupported finish %q", opts.Finish)
	}

	return mmnqNormalized{
		preset: preset,
		scale:  scale,
		pose:   pose,
		stand:  opts.Stand,
		finish: finish,
		seed:   opts.Seed,
		spec:   spec,
		fSpec:  mmnqFinishDefaults(finish),
	}, nil
}

// -----------------------------------------------------------------------------
// Build & Export Pipeline
// -----------------------------------------------------------------------------

type mmnqBuilderSet struct {
	body      mmnqSubmesh
	secondary mmnqSubmesh
	metal     mmnqSubmesh
	plinth    mmnqSubmesh
	accent    mmnqSubmesh
	emissive  mmnqSubmesh
}

func (bs *mmnqBuilderSet) all() []*mmnqSubmesh {
	return []*mmnqSubmesh{&bs.body, &bs.secondary, &bs.metal, &bs.plinth, &bs.accent, &bs.emissive}
}

func mmnqBuild(opts mmnqOptions) (*scenemodel.Built, mmnqReport, error) {
	cfg, err := mmnqNormalize(opts)
	if err != nil {
		return nil, mmnqReport{}, err
	}

	bs := &mmnqBuilderSet{}
	rng := mmnqNewRNG(cfg.seed)

	switch cfg.preset {
	case "fashion":
		mmnqBuildFashion(cfg, rng, bs)
	case "tailor":
		mmnqBuildTailor(cfg, rng, bs)
	case "artist":
		mmnqBuildArtist(cfg, rng, bs)
	case "crashtest":
		mmnqBuildCrashTest(cfg, rng, bs)
	case "horror":
		mmnqBuildHorror(cfg, rng, bs)
	case "cyber":
		mmnqBuildCyber(cfg, rng, bs)
	}

	// Apply uniform scale and ground cleanly on y=0.
	minY := math.Inf(1)
	for _, sm := range bs.all() {
		for i := range sm.positions {
			p := sm.positions[i]
			p.X *= float32(cfg.scale)
			p.Y *= float32(cfg.scale)
			p.Z *= float32(cfg.scale)
			sm.positions[i] = p
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 0 {
		shift := float32(-minY)
		for _, sm := range bs.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	bodyLin := mmnqHexToLinear(cfg.fSpec.hex)
	secLin := mmnqHexToLinear(cfg.spec.secondaryHex)
	metalLin := mmnqHexToLinear(cfg.spec.metalHex)
	plinthLin := mmnqHexToLinear(cfg.spec.plinthHex)
	accentLin := mmnqHexToLinear(cfg.spec.accentHex)
	emissiveLin := mmnqHexToLinear(cfg.spec.emissiveHex)

	plinthMat := scenemodel.Material{
		Name:      "mannequin_plinth",
		BaseColor: math3d.Vec4{X: plinthLin[0], Y: plinthLin[1], Z: plinthLin[2], W: cfg.spec.plinthAlpha},
		Roughness: cfg.spec.plinthR,
		Metallic:  cfg.spec.plinthM,
		AlphaMode: render3d.AlphaOpaque,
	}
	if cfg.spec.plinthGlass {
		plinthMat.AlphaMode = render3d.AlphaBlend
		plinthMat.IOR = 1.5
		plinthMat.DoubleSided = true
	}

	type mmnqSlotDef struct {
		name string
		mesh *mmnqSubmesh
		mat  scenemodel.Material
	}

	slots := []mmnqSlotDef{
		{
			name: "mannequin_body",
			mesh: &bs.body,
			mat: scenemodel.Material{
				Name:      "mannequin_body",
				BaseColor: math3d.Vec4{X: bodyLin[0], Y: bodyLin[1], Z: bodyLin[2], W: 1.0},
				Roughness: cfg.fSpec.roughness,
				Metallic:  cfg.fSpec.metallic,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "mannequin_secondary",
			mesh: &bs.secondary,
			mat: scenemodel.Material{
				Name:        "mannequin_secondary",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: secLin[0], Y: secLin[1], Z: secLin[2], W: 1.0},
				Roughness:   cfg.spec.secondaryR,
				Metallic:    cfg.spec.secondaryM,
				AlphaMode:   render3d.AlphaOpaque,
			},
		},
		{
			name: "mannequin_metal",
			mesh: &bs.metal,
			mat: scenemodel.Material{
				Name:        "mannequin_metal",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: metalLin[0], Y: metalLin[1], Z: metalLin[2], W: 1.0},
				Roughness:   cfg.spec.metalR,
				Metallic:    cfg.spec.metalM,
				AlphaMode:   render3d.AlphaOpaque,
			},
		},
		{
			name: "mannequin_plinth",
			mesh: &bs.plinth,
			mat:  plinthMat,
		},
		{
			name: "mannequin_accent",
			mesh: &bs.accent,
			mat: scenemodel.Material{
				Name:      "mannequin_accent",
				BaseColor: math3d.Vec4{X: accentLin[0], Y: accentLin[1], Z: accentLin[2], W: 1.0},
				Roughness: cfg.spec.accentR,
				Metallic:  cfg.spec.accentM,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "mannequin_emissive",
			mesh: &bs.emissive,
			mat: scenemodel.Material{
				Name:        "mannequin_emissive",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: emissiveLin[0], Y: emissiveLin[1], Z: emissiveLin[2], W: 1.0},
				Roughness:   0.14,
				Metallic:    0.05,
				Emissive: math3d.Vec3{
					X: emissiveLin[0] * cfg.spec.emissiveGain,
					Y: emissiveLin[1] * cfg.spec.emissiveGain,
					Z: emissiveLin[2] * cfg.spec.emissiveGain,
				},
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make(map[uint32]string, len(slots))
	usedMats := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		m := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.mesh.positions,
			Normals:   sl.mesh.normals,
			UVs:       sl.mesh.uvs,
			Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
		})
		for _, v := range m.Positions {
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
		parts = append(parts, scenemodel.Part{
			Mesh:       m,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
		nextID++
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	nodeName := "mannequin_" + cfg.preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mmnqReport{}, fmt.Errorf("gen mesh mannequin: build scene graph: %w", err)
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
	scenelod.NameMaterials(built, matNames)

	rep := mmnqReport{
		Preset:    cfg.preset,
		Scale:     cfg.scale,
		Pose:      cfg.pose,
		Stand:     cfg.stand,
		Finish:    cfg.finish,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: usedMats,
		BoundsMin: mmnqCleanVec3(bMin),
		BoundsMax: mmnqCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmnqWriteGLB(outPath string, opts mmnqOptions) (mmnqReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmnqReport{}, errors.New("gen mesh mannequin: output path is required")
	}

	built, rep, err := mmnqBuild(opts)
	if err != nil {
		return mmnqReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmnqReport{}, fmt.Errorf("gen mesh mannequin: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmnqReport{}, fmt.Errorf("gen mesh mannequin: mkdir: %w", err)
	}
	if err := mmnqWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmnqReport{}, fmt.Errorf("gen mesh mannequin: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Pose Skeleton & Anatomical Layout
// -----------------------------------------------------------------------------

type mmnqVec struct {
	x, y, z float64
}

func mmnqV(x, y, z float64) mmnqVec { return mmnqVec{x, y, z} }

func (v mmnqVec) add(o mmnqVec) mmnqVec { return mmnqVec{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mmnqVec) sub(o mmnqVec) mmnqVec { return mmnqVec{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mmnqVec) mul(s float64) mmnqVec { return mmnqVec{v.x * s, v.y * s, v.z * s} }
func (v mmnqVec) dot(o mmnqVec) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mmnqVec) cross(o mmnqVec) mmnqVec {
	return mmnqVec{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mmnqVec) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mmnqVec) norm() mmnqVec {
	l := v.len()
	if l < mmnqNormalEps {
		return mmnqVec{0, 1, 0}
	}
	return mmnqVec{v.x / l, v.y / l, v.z / l}
}
func (v mmnqVec) lerp(o mmnqVec, t float64) mmnqVec {
	return mmnqVec{
		v.x + (o.x-v.x)*t,
		v.y + (o.y-v.y)*t,
		v.z + (o.z-v.z)*t,
	}
}

func mmnqBasisFromUp(up mmnqVec) (mmnqVec, mmnqVec, mmnqVec) {
	u := up.norm()
	ref := mmnqV(0, 0, 1)
	if math.Abs(u.dot(ref)) > 0.92 {
		ref = mmnqV(1, 0, 0)
	}
	r := ref.cross(u).norm()
	f := u.cross(r).norm()
	return r, u, f
}

type mmnqPose struct {
	pelvis   mmnqVec
	waist    mmnqVec
	chest    mmnqVec
	neckBase mmnqVec
	neckTop  mmnqVec
	headCtr  mmnqVec
	headTilt float64 // sideways roll in radians
	headYaw  float64 // horizontal turn in radians
	headNod  float64 // forward pitch in radians

	lShoulder, lElbow, lWrist, lHand mmnqVec
	rShoulder, rElbow, rWrist, rHand mmnqVec

	lHip, lKnee, lAnkle, lToe mmnqVec
	rHip, rKnee, rAnkle, rToe mmnqVec

	seatTopY float64 // non-zero only for seated pose
}

func mmnqComputePose(pose string, rng *mmnqRNG, standHeight float64) mmnqPose {
	jitter := (rng.float64() - 0.5) * 0.015
	yawJitter := (rng.float64() - 0.5) * 0.12
	y0 := standHeight

	switch pose {
	case "contrapposto":
		return mmnqPose{
			pelvis:   mmnqV(0.025, y0+0.91, 0.00),
			waist:    mmnqV(0.012, y0+1.09, 0.005),
			chest:    mmnqV(-0.012, y0+1.31, 0.012),
			neckBase: mmnqV(-0.018, y0+1.45, 0.005),
			neckTop:  mmnqV(-0.020, y0+1.53, 0.008),
			headCtr:  mmnqV(-0.022, y0+1.65, 0.012),
			headTilt: 0.06 + jitter,
			headYaw:  0.16 + yawJitter,
			headNod:  0.03,

			lShoulder: mmnqV(-0.205, y0+1.41, 0.005),
			lElbow:    mmnqV(-0.285, y0+1.16, -0.020),
			lWrist:    mmnqV(-0.185, y0+0.97, 0.045),
			lHand:     mmnqV(-0.155, y0+0.90, 0.055),

			rShoulder: mmnqV(0.185, y0+1.38, 0.008),
			rElbow:    mmnqV(0.245, y0+1.10, -0.010),
			rWrist:    mmnqV(0.235, y0+0.84, 0.025),
			rHand:     mmnqV(0.228, y0+0.74, 0.032),

			lHip:   mmnqV(-0.085, y0+0.87, 0.005),
			lKnee:  mmnqV(-0.115, y0+0.48, 0.075),
			lAnkle: mmnqV(-0.135, y0+0.08, 0.050),
			lToe:   mmnqV(-0.155, y0+0.022, 0.175),

			rHip:   mmnqV(0.115, y0+0.91, -0.005),
			rKnee:  mmnqV(0.092, y0+0.49, -0.005),
			rAnkle: mmnqV(0.065, y0+0.08, -0.015),
			rToe:   mmnqV(0.075, y0+0.022, 0.115),
		}

	case "action":
		return mmnqPose{
			pelvis:   mmnqV(0.00, y0+0.89, 0.01),
			waist:    mmnqV(0.005, y0+1.06, 0.045),
			chest:    mmnqV(0.010, y0+1.27, 0.095),
			neckBase: mmnqV(0.012, y0+1.41, 0.115),
			neckTop:  mmnqV(0.014, y0+1.49, 0.125),
			headCtr:  mmnqV(0.015, y0+1.61, 0.138),
			headTilt: -0.04 + jitter,
			headYaw:  -0.14 + yawJitter,
			headNod:  -0.06,

			lShoulder: mmnqV(-0.185, y0+1.37, 0.095),
			lElbow:    mmnqV(-0.245, y0+1.17, 0.220),
			lWrist:    mmnqV(-0.175, y0+1.26, 0.385),
			lHand:     mmnqV(-0.145, y0+1.29, 0.455),

			rShoulder: mmnqV(0.205, y0+1.36, 0.085),
			rElbow:    mmnqV(0.265, y0+1.13, -0.075),
			rWrist:    mmnqV(0.255, y0+0.96, -0.215),
			rHand:     mmnqV(0.248, y0+0.90, -0.275),

			lHip:   mmnqV(-0.095, y0+0.86, 0.015),
			lKnee:  mmnqV(-0.110, y0+0.49, 0.195),
			lAnkle: mmnqV(-0.105, y0+0.08, 0.165),
			lToe:   mmnqV(-0.108, y0+0.022, 0.295),

			rHip:   mmnqV(0.095, y0+0.86, -0.010),
			rKnee:  mmnqV(0.105, y0+0.47, -0.105),
			rAnkle: mmnqV(0.110, y0+0.09, -0.235),
			rToe:   mmnqV(0.112, y0+0.022, -0.125),
		}

	case "seated":
		seatY := y0 + 0.46
		return mmnqPose{
			pelvis:   mmnqV(0.00, seatY+0.08, -0.04),
			waist:    mmnqV(0.00, seatY+0.26, -0.03),
			chest:    mmnqV(0.00, seatY+0.48, -0.01),
			neckBase: mmnqV(0.00, seatY+0.62, -0.015),
			neckTop:  mmnqV(0.00, seatY+0.70, -0.010),
			headCtr:  mmnqV(0.00, seatY+0.82, -0.005),
			headTilt: 0.03 + jitter,
			headYaw:  0.10 + yawJitter,
			headNod:  0.04,

			lShoulder: mmnqV(-0.195, seatY+0.58, -0.015),
			lElbow:    mmnqV(-0.240, seatY+0.32, 0.045),
			lWrist:    mmnqV(-0.165, seatY+0.19, 0.250),
			lHand:     mmnqV(-0.135, seatY+0.16, 0.320),

			rShoulder: mmnqV(0.195, seatY+0.58, -0.015),
			rElbow:    mmnqV(0.240, seatY+0.32, 0.045),
			rWrist:    mmnqV(0.165, seatY+0.19, 0.250),
			rHand:     mmnqV(0.135, seatY+0.16, 0.320),

			lHip:   mmnqV(-0.105, seatY+0.07, 0.01),
			lKnee:  mmnqV(-0.120, seatY+0.04, 0.41),
			lAnkle: mmnqV(-0.115, y0+0.08, 0.43),
			lToe:   mmnqV(-0.120, y0+0.022, 0.56),

			rHip:   mmnqV(0.105, seatY+0.07, 0.01),
			rKnee:  mmnqV(0.120, seatY+0.04, 0.41),
			rAnkle: mmnqV(0.115, y0+0.08, 0.43),
			rToe:   mmnqV(0.120, y0+0.022, 0.56),

			seatTopY: seatY,
		}

	default: // neutral
		return mmnqPose{
			pelvis:   mmnqV(0.00, y0+0.90, 0.00),
			waist:    mmnqV(0.00, y0+1.08, 0.00),
			chest:    mmnqV(0.00, y0+1.30, 0.008),
			neckBase: mmnqV(0.00, y0+1.44, 0.002),
			neckTop:  mmnqV(0.00, y0+1.52, 0.004),
			headCtr:  mmnqV(0.00, y0+1.64, 0.008),
			headTilt: jitter * 0.4,
			headYaw:  yawJitter * 0.3,
			headNod:  0.0,

			lShoulder: mmnqV(-0.200, y0+1.40, 0.00),
			lElbow:    mmnqV(-0.255, y0+1.12, -0.012),
			lWrist:    mmnqV(-0.265, y0+0.85, 0.022),
			lHand:     mmnqV(-0.268, y0+0.75, 0.032),

			rShoulder: mmnqV(0.200, y0+1.40, 0.00),
			rElbow:    mmnqV(0.255, y0+1.12, -0.012),
			rWrist:    mmnqV(0.265, y0+0.85, 0.022),
			rHand:     mmnqV(0.268, y0+0.75, 0.032),

			lHip:   mmnqV(-0.098, y0+0.88, 0.00),
			lKnee:  mmnqV(-0.100, y0+0.48, 0.008),
			lAnkle: mmnqV(-0.102, y0+0.08, 0.00),
			lToe:   mmnqV(-0.105, y0+0.022, 0.130),

			rHip:   mmnqV(0.098, y0+0.88, 0.00),
			rKnee:  mmnqV(0.100, y0+0.48, 0.008),
			rAnkle: mmnqV(0.102, y0+0.08, 0.00),
			rToe:   mmnqV(0.105, y0+0.022, 0.130),
		}
	}
}

func mmnqHeadBasis(p mmnqPose) (mmnqVec, mmnqVec, mmnqVec) {
	// Start from canonical right/up/fwd and apply yaw, nod, tilt.
	r := mmnqV(1, 0, 0)
	u := mmnqV(0, 1, 0)
	f := mmnqV(0, 0, 1)

	rotY := func(v mmnqVec, a float64) mmnqVec {
		c, s := math.Cos(a), math.Sin(a)
		return mmnqV(v.x*c+v.z*s, v.y, -v.x*s+v.z*c)
	}
	rotX := func(v mmnqVec, a float64) mmnqVec {
		c, s := math.Cos(a), math.Sin(a)
		return mmnqV(v.x, v.y*c-v.z*s, v.y*s+v.z*c)
	}
	rotZ := func(v mmnqVec, a float64) mmnqVec {
		c, s := math.Cos(a), math.Sin(a)
		return mmnqV(v.x*c-v.y*s, v.x*s+v.y*c, v.z)
	}

	apply := func(v mmnqVec) mmnqVec {
		v = rotZ(v, p.headTilt)
		v = rotX(v, p.headNod)
		v = rotY(v, p.headYaw)
		return v.norm()
	}
	return apply(r), apply(u), apply(f)
}

// -----------------------------------------------------------------------------
// Shared Anatomical Builders
// -----------------------------------------------------------------------------

type mmnqRing struct {
	center     mmnqVec
	rx, rz     float64
	frontBoost float64 // extra forward fullness (chest/bust)
}

func mmnqAddContouredTorso(m *mmnqSubmesh, p mmnqPose, segs int, slim float64) {
	pelvisLow := p.pelvis.add(mmnqV(0, -0.095, 0))
	hipBand := p.pelvis.add(mmnqV(0, -0.015, 0.005))
	waistLow := p.pelvis.lerp(p.waist, 0.55)
	ribLow := p.waist.lerp(p.chest, 0.45)
	bust := p.chest.add(mmnqV(0, -0.015, 0.010))
	upperChest := p.chest.lerp(p.neckBase, 0.52)
	collar := p.neckBase.add(mmnqV(0, -0.01, 0))

	rings := []mmnqRing{
		{center: pelvisLow, rx: 0.105 * slim, rz: 0.072 * slim},
		{center: hipBand, rx: 0.168 * slim, rz: 0.108 * slim},
		{center: waistLow, rx: 0.132 * slim, rz: 0.090 * slim},
		{center: p.waist, rx: 0.118 * slim, rz: 0.084 * slim},
		{center: ribLow, rx: 0.145 * slim, rz: 0.102 * slim, frontBoost: 0.012 * slim},
		{center: bust, rx: 0.168 * slim, rz: 0.114 * slim, frontBoost: 0.026 * slim},
		{center: upperChest, rx: 0.184 * slim, rz: 0.096 * slim},
		{center: collar, rx: 0.082 * slim, rz: 0.068 * slim},
	}
	mmnqAddLoftRings(m, rings, segs, true, true)
}

func mmnqAddStylizedHeadAndNeck(body *mmnqSubmesh, p mmnqPose, segs int) {
	mmnqAddCylinder(body, p.neckBase.add(mmnqV(0, -0.015, 0)), p.neckTop.add(mmnqV(0, 0.02, 0)), 0.056, 0.048, segs, true, true)
	r, u, f := mmnqHeadBasis(p)
	// Cranium ellipsoid + subtle tapered jawline chin.
	mmnqAddOrientedEllipsoid(body, p.headCtr, r, u, f, 0.086, 0.114, 0.098, segs, segs/2+2)
	chinCtr := p.headCtr.add(u.mul(-0.068)).add(f.mul(0.030))
	mmnqAddOrientedEllipsoid(body, chinCtr, r, u, f, 0.056, 0.055, 0.068, segs, segs/2)
}

func mmnqAddLimb(body, joint *mmnqSubmesh, a, b, c, tip mmnqVec, r0, r1, r2, rTip float64, segs int, explicitJoints bool) {
	mmnqAddCylinder(body, a, b, r0, r1, segs, true, true)
	mmnqAddCylinder(body, b, c, r1*0.95, r2, segs, true, true)
	// Stylized hand or foot.
	dir := tip.sub(c)
	if dir.len() > 1e-4 {
		r, u, f := mmnqBasisFromUp(dir)
		mid := c.lerp(tip, 0.55)
		mmnqAddOrientedEllipsoid(body, mid, r, u, f, r2*0.95, dir.len()*0.55, rTip, segs, segs/2)
	}
	jTarget := body
	if explicitJoints && joint != nil {
		jTarget = joint
	}
	mmnqAddEllipsoid(jTarget, a, r0*1.04, r0*1.04, r0*1.04, segs, segs/2)
	mmnqAddEllipsoid(jTarget, b, r1*1.04, r1*1.04, r1*1.04, segs, segs/2)
	mmnqAddEllipsoid(jTarget, c, r2*1.02, r2*1.02, r2*1.02, segs, segs/2)
}

func mmnqAddFoot(body *mmnqSubmesh, ankle, toe mmnqVec, segs int) {
	heel := ankle.add(mmnqV(0, -0.052, -0.032))
	fore := toe.add(mmnqV(0, 0.010, -0.015))
	mmnqAddCylinder(body, ankle, heel.add(mmnqV(0, 0.018, 0.010)), 0.040, 0.038, segs, true, true)
	mmnqAddCylinder(body, heel.add(mmnqV(0, 0.016, 0.005)), fore, 0.042, 0.036, segs, true, true)
	mmnqAddEllipsoid(body, fore.add(mmnqV(0, -0.004, 0.016)), 0.042, 0.020, 0.036, segs, segs/2)
}

// -----------------------------------------------------------------------------
// Preset 1: Fashion (Retail Store Mannequin)
// -----------------------------------------------------------------------------

func mmnqBuildFashion(cfg mmnqNormalized, rng *mmnqRNG, bs *mmnqBuilderSet) {
	standH := 0.0
	if cfg.stand {
		standH = 0.036
	}
	p := mmnqComputePose(cfg.pose, rng, standH)
	segs := 16

	mmnqAddContouredTorso(&bs.body, p, segs, 1.0)
	mmnqAddStylizedHeadAndNeck(&bs.body, p, segs)

	// Subtle collar/waist articulation seams on retail display mannequin.
	mmnqAddCylinder(&bs.accent, p.waist.add(mmnqV(0, -0.005, 0)), p.waist.add(mmnqV(0, 0.005, 0)), 0.119, 0.119, segs, false, false)
	mmnqAddCylinder(&bs.secondary, p.neckBase.add(mmnqV(0, -0.006, 0)), p.neckBase.add(mmnqV(0, 0.008, 0)), 0.060, 0.058, segs, true, true)

	// Arms.
	mmnqAddLimb(&bs.body, nil, p.lShoulder, p.lElbow, p.lWrist, p.lHand, 0.052, 0.038, 0.027, 0.022, segs, false)
	mmnqAddLimb(&bs.body, nil, p.rShoulder, p.rElbow, p.rWrist, p.rHand, 0.052, 0.038, 0.027, 0.022, segs, false)

	// Legs + sculpted feet.
	mmnqAddCylinder(&bs.body, p.lHip, p.lKnee, 0.078, 0.054, segs, true, true)
	mmnqAddCylinder(&bs.body, p.lKnee, p.lAnkle, 0.052, 0.037, segs, true, true)
	mmnqAddEllipsoid(&bs.body, p.lKnee, 0.055, 0.055, 0.055, segs, segs/2)
	mmnqAddFoot(&bs.body, p.lAnkle, p.lToe, segs)

	mmnqAddCylinder(&bs.body, p.rHip, p.rKnee, 0.078, 0.054, segs, true, true)
	mmnqAddCylinder(&bs.body, p.rKnee, p.rAnkle, 0.052, 0.037, segs, true, true)
	mmnqAddEllipsoid(&bs.body, p.rKnee, 0.055, 0.055, 0.055, segs, segs/2)
	mmnqAddFoot(&bs.body, p.rAnkle, p.rToe, segs)

	if cfg.stand {
		// Circular tempered-glass display plinth with chrome perimeter bezel and calf-support rod.
		mmnqAddCylinder(&bs.plinth, mmnqV(0, 0.006, 0), mmnqV(0, standH, 0), 0.315, 0.315, 28, true, true)
		mmnqAddCylinder(&bs.metal, mmnqV(0, 0.0, 0), mmnqV(0, 0.012, 0), 0.324, 0.324, 28, true, true)
		mmnqAddCylinder(&bs.metal, mmnqV(0, standH-0.004, 0), mmnqV(0, standH+0.003, 0), 0.322, 0.322, 28, false, false)

		if cfg.pose == "seated" {
			// Modern glossy display cube stool for seated fashion pose.
			mmnqAddBox(&bs.secondary, 0, standH+(p.seatTopY-standH)*0.5, -0.05, 0.36, p.seatTopY-standH, 0.34)
			mmnqAddBox(&bs.metal, 0, p.seatTopY-0.008, -0.05, 0.37, 0.016, 0.35)
		} else {
			// Chrome calf-support rod anchored to right calf & plinth flange.
			rodX := p.rAnkle.x
			rodZ := p.rAnkle.z - 0.065
			calfY := standH + 0.34
			mmnqAddCylinder(&bs.metal, mmnqV(rodX, standH, rodZ), mmnqV(rodX, standH+0.018, rodZ), 0.044, 0.036, 16, true, true)
			mmnqAddCylinder(&bs.metal, mmnqV(rodX, standH, rodZ), mmnqV(rodX, calfY, rodZ), 0.011, 0.011, 12, true, true)
			mmnqAddCylinder(&bs.metal, mmnqV(rodX, calfY, rodZ), mmnqV(p.rAnkle.x, calfY, p.rAnkle.z), 0.009, 0.009, 10, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 2: Tailor (Victorian Dressmaker Linen Bust on Scrolled Wooden Tripod)
// -----------------------------------------------------------------------------

func mmnqBuildTailor(cfg mmnqNormalized, rng *mmnqRNG, bs *mmnqBuilderSet) {
	segs := 20
	hipY := 0.06
	if cfg.stand {
		hipY = 0.84
	}
	yaw := (rng.float64() - 0.5) * 0.14
	if cfg.pose == "contrapposto" {
		yaw += 0.18
	} else if cfg.pose == "action" {
		yaw -= 0.22
	}

	// Classic high-waisted Victorian dressmaker torso loft.
	rings := []mmnqRing{
		{center: mmnqV(0, hipY+0.00, 0.00), rx: 0.155, rz: 0.112},
		{center: mmnqV(0, hipY+0.08, 0.002), rx: 0.172, rz: 0.122},
		{center: mmnqV(0, hipY+0.18, 0.004), rx: 0.132, rz: 0.095},
		{center: mmnqV(0, hipY+0.26, 0.004), rx: 0.112, rz: 0.084},
		{center: mmnqV(0, hipY+0.36, 0.008), rx: 0.146, rz: 0.106, frontBoost: 0.016},
		{center: mmnqV(0, hipY+0.46, 0.010), rx: 0.174, rz: 0.118, frontBoost: 0.032},
		{center: mmnqV(0, hipY+0.57, 0.004), rx: 0.182, rz: 0.096},
		{center: mmnqV(0, hipY+0.64, 0.000), rx: 0.086, rz: 0.072},
		{center: mmnqV(0, hipY+0.71, 0.000), rx: 0.056, rz: 0.054},
	}
	mmnqAddLoftRings(&bs.body, rings, segs, true, true)

	// Stitched princess-seam piping ribs (front center, back center, and side seams).
	seamAngles := []float64{0, math.Pi, math.Pi * 0.5, -math.Pi * 0.5, 0.48, -0.48}
	for _, ang := range seamAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		for i := 0; i < len(rings)-2; i++ {
			r0, r1 := rings[i], rings[i+1]
			p0 := mmnqRingPoint(r0, ca, sa)
			p1 := mmnqRingPoint(r1, ca, sa)
			mmnqAddCylinder(&bs.accent, p0, p1, 0.0028, 0.0028, 6, true, true)
		}
	}

	// Lower wooden torso cap under the dressmaker hip.
	mmnqAddCylinder(&bs.secondary, mmnqV(0, hipY-0.022, 0), mmnqV(0, hipY+0.004, 0), 0.142, 0.156, segs, true, true)

	// Brass neck collar & turned wooden neck finial.
	neckTop := hipY + 0.71
	mmnqAddLatheY(&bs.metal, neckTop-0.010, [][2]float64{
		{0.058, 0.000},
		{0.062, 0.010},
		{0.056, 0.022},
		{0.044, 0.030},
	}, segs)
	mmnqAddLatheY(&bs.secondary, neckTop+0.020, [][2]float64{
		{0.038, 0.000},
		{0.024, 0.018},
		{0.046, 0.046},
		{0.044, 0.064},
		{0.022, 0.086},
		{0.014, 0.102},
		{0.003, 0.112},
	}, segs)

	if cfg.stand {
		// Adjustable brass stem + turned dark-wood central column.
		mmnqAddCylinder(&bs.metal, mmnqV(0, 0.42, 0), mmnqV(0, hipY-0.018, 0), 0.016, 0.016, 14, true, true)
		mmnqAddCylinder(&bs.metal, mmnqV(0, 0.48, 0), mmnqV(0, 0.51, 0), 0.028, 0.024, 14, true, true)
		mmnqAddLatheY(&bs.plinth, 0.14, [][2]float64{
			{0.032, 0.00},
			{0.052, 0.06},
			{0.044, 0.12},
			{0.058, 0.18},
			{0.036, 0.25},
			{0.042, 0.30},
			{0.030, 0.35},
		}, 18)

		// Three scrolled dark-wood tripod legs grounded at y=0.
		for i := 0; i < 3; i++ {
			a := yaw + float64(i)*2.0*math.Pi/3.0
			dx, dz := math.Cos(a), math.Sin(a)
			pHub := mmnqV(dx*0.038, 0.26, dz*0.038)
			pMid := mmnqV(dx*0.165, 0.17, dz*0.165)
			pFoot := mmnqV(dx*0.285, 0.030, dz*0.285)
			pPad := mmnqV(dx*0.295, 0.00, dz*0.295)
			mmnqAddCylinder(&bs.plinth, pHub, pMid, 0.024, 0.021, 10, true, true)
			mmnqAddCylinder(&bs.plinth, pMid, pFoot, 0.021, 0.017, 10, true, true)
			mmnqAddCylinder(&bs.plinth, pFoot, pPad, 0.022, 0.024, 12, true, true)
			// Decorative brass foot ferrule.
			mmnqAddCylinder(&bs.metal, pPad.add(mmnqV(0, 0.002, 0)), pPad.add(mmnqV(0, 0.016, 0)), 0.024, 0.020, 12, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 3: Artist (Articulated Wooden Lay-Figure)
// -----------------------------------------------------------------------------

func mmnqBuildArtist(cfg mmnqNormalized, rng *mmnqRNG, bs *mmnqBuilderSet) {
	// Tabletop artist lay-figure (~0.48m tall before -scale).
	const s = 0.28
	standH := 0.0
	if cfg.stand {
		standH = 0.075
	}
	p := mmnqComputePose(cfg.pose, rng, standH)
	segs := 14

	// Scale helper around y=0 so pose proportions stay exact at tabletop scale.
	sv := func(v mmnqVec) mmnqVec { return v.mul(s) }
	sr := func(r float64) float64 { return r * s }

	// Segmented wooden torso: carved pelvis block, waist ball joint, ribcage block.
	mmnqAddCylinder(&bs.body, sv(p.pelvis.add(mmnqV(0, -0.07, 0))), sv(p.pelvis.add(mmnqV(0, 0.07, 0))), sr(0.128), sr(0.112), segs, true, true)
	mmnqAddEllipsoid(&bs.secondary, sv(p.waist), sr(0.088), sr(0.088), sr(0.088), segs, segs/2)
	mmnqAddCylinder(&bs.body, sv(p.waist.add(mmnqV(0, 0.05, 0))), sv(p.chest.add(mmnqV(0, 0.12, 0))), sr(0.112), sr(0.158), segs, true, true)

	// Neck ball + wooden peg + egg-shaped lay-figure head.
	mmnqAddEllipsoid(&bs.secondary, sv(p.neckBase), sr(0.052), sr(0.052), sr(0.052), segs, segs/2)
	mmnqAddCylinder(&bs.body, sv(p.neckBase), sv(p.neckTop), sr(0.044), sr(0.042), segs, true, true)
	r, u, f := mmnqHeadBasis(p)
	mmnqAddOrientedEllipsoid(&bs.body, sv(p.headCtr), r, u, f, sr(0.082), sr(0.112), sr(0.092), segs, segs/2+2)

	// Helper for wooden tapered limb with explicit spherical ball joints + brass pin collars.
	addArtLimb := func(a, b, c, tip mmnqVec, r0, r1, r2 float64) {
		pa, pb, pc, pt := sv(a), sv(b), sv(c), sv(tip)
		// Shrink wooden sleeves slightly so ball joints sit visibly between segments.
		ab0 := pa.lerp(pb, 0.14)
		ab1 := pa.lerp(pb, 0.86)
		bc0 := pb.lerp(pc, 0.14)
		bc1 := pb.lerp(pc, 0.86)
		mmnqAddCylinder(&bs.body, ab0, ab1, sr(r0), sr(r1), segs, true, true)
		mmnqAddCylinder(&bs.body, bc0, bc1, sr(r1*0.92), sr(r2), segs, true, true)
		mmnqAddEllipsoid(&bs.secondary, pa, sr(r0*1.05), sr(r0*1.05), sr(r0*1.05), segs, segs/2)
		mmnqAddEllipsoid(&bs.secondary, pb, sr(r1*1.08), sr(r1*1.08), sr(r1*1.08), segs, segs/2)
		mmnqAddEllipsoid(&bs.secondary, pc, sr(r2*1.05), sr(r2*1.05), sr(r2*1.05), segs, segs/2)
		// Brass hinge pins through elbow/knee.
		mmnqAddCylinder(&bs.metal, pb.add(mmnqV(-sr(r1*1.22), 0, 0)), pb.add(mmnqV(sr(r1*1.22), 0, 0)), sr(0.012), sr(0.012), 8, true, true)
		// Wooden paddle hand/foot.
		dir := pt.sub(pc)
		if dir.len() > 1e-5 {
			hr, hu, hf := mmnqBasisFromUp(dir)
			mmnqAddOrientedEllipsoid(&bs.body, pc.lerp(pt, 0.55), hr, hu, hf, sr(r2*1.0), dir.len()*0.52, sr(r2*0.65), segs, segs/2)
		}
	}

	addArtLimb(p.lShoulder, p.lElbow, p.lWrist, p.lHand, 0.052, 0.042, 0.030)
	addArtLimb(p.rShoulder, p.rElbow, p.rWrist, p.rHand, 0.052, 0.042, 0.030)
	addArtLimb(p.lHip, p.lKnee, p.lAnkle, p.lToe, 0.072, 0.054, 0.038)
	addArtLimb(p.rHip, p.rKnee, p.rAnkle, p.rToe, 0.072, 0.054, 0.038)

	if cfg.stand {
		// Turned circular wooden base + vertical brass support rod into pelvis.
		mmnqAddLatheY(&bs.plinth, 0.0, [][2]float64{
			{0.092, 0.000},
			{0.092, 0.010},
			{0.084, 0.016},
			{0.076, 0.022},
			{0.000, 0.022},
		}, 24)
		pelv := sv(p.pelvis)
		mmnqAddCylinder(&bs.metal, mmnqV(pelv.x, 0.018, pelv.z), mmnqV(pelv.x, pelv.y-sr(0.05), pelv.z), 0.0045, 0.0045, 10, true, true)
		mmnqAddCylinder(&bs.metal, mmnqV(pelv.x, 0.020, pelv.z), mmnqV(pelv.x, 0.028, pelv.z), 0.014, 0.011, 12, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: Crash-Test Dummy (Yellow & Black with Quartered Calibration Targets)
// -----------------------------------------------------------------------------

func mmnqBuildCrashTest(cfg mmnqNormalized, rng *mmnqRNG, bs *mmnqBuilderSet) {
	standH := 0.0
	if cfg.stand {
		standH = 0.032
	}
	p := mmnqComputePose(cfg.pose, rng, standH)
	segs := 16

	// Yellow torso with black segmented rubber neck ribs and chest harness.
	mmnqAddContouredTorso(&bs.body, p, segs, 1.04)
	for i := 0; i < 4; i++ {
		t := float64(i) / 3.0
		c := p.neckBase.lerp(p.neckTop, t)
		mmnqAddCylinder(&bs.secondary, c.add(mmnqV(0, -0.007, 0)), c.add(mmnqV(0, 0.007, 0)), 0.056, 0.056, segs, true, true)
	}
	// Black waist belt and vertical sternum strap.
	mmnqAddCylinder(&bs.secondary, p.waist.add(mmnqV(0, -0.022, 0)), p.waist.add(mmnqV(0, 0.022, 0)), 0.128, 0.128, segs, true, true)
	mmnqAddCylinder(&bs.secondary, p.waist.add(mmnqV(0, 0.02, 0.095)), p.chest.add(mmnqV(0, 0.08, 0.115)), 0.018, 0.018, 8, true, true)

	// Crash-test head with flat jaw profile.
	r, u, f := mmnqHeadBasis(p)
	mmnqAddOrientedEllipsoid(&bs.body, p.headCtr, r, u, f, 0.090, 0.115, 0.102, segs, segs/2+2)
	// Black nose/faceplate strip.
	faceBar := p.headCtr.add(f.mul(0.092)).add(u.mul(-0.010))
	mmnqAddOrientedBox(&bs.secondary, faceBar, r, u, f, 0.016, 0.085, 0.014)

	// Limbs with matte-black mechanical joint hinges and steel bolts.
	mmnqAddLimb(&bs.body, &bs.secondary, p.lShoulder, p.lElbow, p.lWrist, p.lHand, 0.056, 0.044, 0.032, 0.026, segs, true)
	mmnqAddLimb(&bs.body, &bs.secondary, p.rShoulder, p.rElbow, p.rWrist, p.rHand, 0.056, 0.044, 0.032, 0.026, segs, true)

	mmnqAddCylinder(&bs.body, p.lHip, p.lKnee, 0.082, 0.058, segs, true, true)
	mmnqAddCylinder(&bs.body, p.lKnee, p.lAnkle, 0.056, 0.040, segs, true, true)
	mmnqAddEllipsoid(&bs.secondary, p.lHip, 0.072, 0.072, 0.072, segs, segs/2)
	mmnqAddEllipsoid(&bs.secondary, p.lKnee, 0.060, 0.060, 0.060, segs, segs/2)
	mmnqAddEllipsoid(&bs.secondary, p.lAnkle, 0.042, 0.042, 0.042, segs, segs/2)
	mmnqAddFoot(&bs.secondary, p.lAnkle, p.lToe, segs)

	mmnqAddCylinder(&bs.body, p.rHip, p.rKnee, 0.082, 0.058, segs, true, true)
	mmnqAddCylinder(&bs.body, p.rKnee, p.rAnkle, 0.056, 0.040, segs, true, true)
	mmnqAddEllipsoid(&bs.secondary, p.rHip, 0.072, 0.072, 0.072, segs, segs/2)
	mmnqAddEllipsoid(&bs.secondary, p.rKnee, 0.060, 0.060, 0.060, segs, segs/2)
	mmnqAddEllipsoid(&bs.secondary, p.rAnkle, 0.042, 0.042, 0.042, segs, segs/2)
	mmnqAddFoot(&bs.secondary, p.rAnkle, p.rToe, segs)

	// Quartered black/yellow circular calibration target decals.
	mmnqAddQuarteredTarget(&bs.body, &bs.accent, p.headCtr.add(r.mul(0.091)), r, u, 0.034, 0.005, 16)
	mmnqAddQuarteredTarget(&bs.body, &bs.accent, p.headCtr.add(r.mul(-0.091)), r.mul(-1), u, 0.034, 0.005, 16)
	mmnqAddQuarteredTarget(&bs.body, &bs.accent, p.chest.add(mmnqV(0, 0.00, 0.145)), mmnqV(0, 0, 1), mmnqV(0, 1, 0), 0.048, 0.006, 16)
	mmnqAddQuarteredTarget(&bs.body, &bs.accent, p.lShoulder.add(mmnqV(-0.058, 0, 0)), mmnqV(-1, 0, 0), mmnqV(0, 1, 0), 0.032, 0.005, 12)
	mmnqAddQuarteredTarget(&bs.body, &bs.accent, p.rShoulder.add(mmnqV(0.058, 0, 0)), mmnqV(1, 0, 0), mmnqV(0, 1, 0), 0.032, 0.005, 12)
	mmnqAddQuarteredTarget(&bs.body, &bs.accent, p.lKnee.add(mmnqV(-0.062, 0, 0)), mmnqV(-1, 0, 0), mmnqV(0, 1, 0), 0.034, 0.005, 12)
	mmnqAddQuarteredTarget(&bs.body, &bs.accent, p.rKnee.add(mmnqV(0.062, 0, 0)), mmnqV(1, 0, 0), mmnqV(0, 1, 0), 0.034, 0.005, 12)

	// Steel joint bolts on elbows & knees.
	for _, pt := range []mmnqVec{p.lElbow, p.rElbow, p.lKnee, p.rKnee} {
		mmnqAddCylinder(&bs.metal, pt.add(mmnqV(-0.064, 0, 0)), pt.add(mmnqV(0.064, 0, 0)), 0.010, 0.010, 8, true, true)
	}

	if cfg.stand {
		// Heavy circular industrial steel calibration base plate with yellow/black rim markers.
		mmnqAddCylinder(&bs.plinth, mmnqV(0, 0, 0), mmnqV(0, standH, 0), 0.36, 0.35, 28, true, true)
		mmnqAddCylinder(&bs.metal, mmnqV(0, standH, 0), mmnqV(0, standH+0.004, 0), 0.30, 0.30, 24, true, true)
		mmnqAddQuarteredTarget(&bs.body, &bs.accent, mmnqV(0, standH+0.005, 0.24), mmnqV(0, 1, 0), mmnqV(0, 0, 1), 0.055, 0.004, 16)
		if cfg.pose == "seated" {
			mmnqAddBox(&bs.plinth, 0, standH+(p.seatTopY-standH)*0.5, -0.05, 0.40, p.seatTopY-standH, 0.38)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Horror (Weathered Cracked Abandoned-Mall Mannequin)
// -----------------------------------------------------------------------------

func mmnqBuildHorror(cfg mmnqNormalized, rng *mmnqRNG, bs *mmnqBuilderSet) {
	standH := 0.0
	if cfg.stand {
		standH = 0.042
	}
	p := mmnqComputePose(cfg.pose, rng, standH)
	// Eerie unnatural head tilt & forward slump.
	p.headTilt = 0.46 + (rng.float64()-0.5)*0.12
	p.headNod = 0.22 + (rng.float64()-0.5)*0.08
	p.headYaw = -0.26 + (rng.float64()-0.5)*0.18
	segs := 14

	mmnqAddContouredTorso(&bs.body, p, segs, 0.98)
	mmnqAddStylizedHeadAndNeck(&bs.body, p, segs)

	// Right arm intact; left arm detached (hollow dark socket at left shoulder).
	mmnqAddLimb(&bs.body, nil, p.rShoulder, p.rElbow, p.rWrist, p.rHand, 0.050, 0.037, 0.026, 0.021, segs, false)
	mmnqAddEllipsoid(&bs.secondary, p.lShoulder, 0.052, 0.052, 0.042, 12, 6)
	mmnqAddCylinder(&bs.accent, p.lShoulder.add(mmnqV(0.01, 0, 0)), p.lShoulder.add(mmnqV(-0.042, -0.01, 0)), 0.040, 0.034, 12, true, true)

	// Detached left arm resting on the base/floor beside the feet.
	armYaw := 0.55 + (rng.float64()-0.5)*0.40
	ca, sa := math.Cos(armYaw), math.Sin(armYaw)
	a0 := mmnqV(-0.22, standH+0.038, 0.04)
	a1 := a0.add(mmnqV(ca*0.26, -0.004, sa*0.26))
	a2 := a1.add(mmnqV(math.Cos(armYaw+0.35)*0.24, -0.006, math.Sin(armYaw+0.35)*0.24))
	a3 := a2.add(mmnqV(math.Cos(armYaw+0.42)*0.09, -0.004, math.Sin(armYaw+0.42)*0.09))
	mmnqAddLimb(&bs.body, nil, a0, a1, a2, a3, 0.044, 0.035, 0.025, 0.020, 12, false)
	mmnqAddEllipsoid(&bs.secondary, a0, 0.040, 0.036, 0.036, 10, 6)

	// Legs.
	mmnqAddCylinder(&bs.body, p.lHip, p.lKnee, 0.076, 0.052, segs, true, true)
	mmnqAddCylinder(&bs.body, p.lKnee, p.lAnkle, 0.050, 0.036, segs, true, true)
	mmnqAddEllipsoid(&bs.body, p.lKnee, 0.052, 0.052, 0.052, segs, segs/2)
	mmnqAddFoot(&bs.body, p.lAnkle, p.lToe, segs)

	mmnqAddCylinder(&bs.body, p.rHip, p.rKnee, 0.076, 0.052, segs, true, true)
	mmnqAddCylinder(&bs.body, p.rKnee, p.rAnkle, 0.050, 0.036, segs, true, true)
	mmnqAddEllipsoid(&bs.body, p.rKnee, 0.052, 0.052, 0.052, segs, segs/2)
	mmnqAddFoot(&bs.body, p.rAnkle, p.rToe, segs)

	// Jagged dark plaster crack relief lines across torso and head.
	crackStarts := []mmnqVec{
		p.chest.add(mmnqV(-0.06, 0.05, 0.132)),
		p.chest.add(mmnqV(0.05, -0.03, 0.128)),
		p.waist.add(mmnqV(-0.04, 0.02, 0.088)),
		p.headCtr.add(mmnqV(0.02, 0.04, 0.094)),
	}
	for _, start := range crackStarts {
		cur := start
		for step := 0; step < 3; step++ {
			dx := (rng.float64() - 0.5) * 0.065
			dy := -0.035 - rng.float64()*0.035
			next := cur.add(mmnqV(dx, dy, 0.002))
			mmnqAddCylinder(&bs.accent, cur, next, 0.0055, 0.0038, 6, true, true)
			cur = next
		}
	}

	if cfg.stand {
		// Scuffed abandoned-mall concrete/tile circular plinth with rusted pole.
		mmnqAddCylinder(&bs.plinth, mmnqV(0, 0, 0), mmnqV(0, standH, 0), 0.35, 0.34, 20, true, true)
		mmnqAddCylinder(&bs.secondary, mmnqV(0, standH-0.005, 0), mmnqV(0, standH+0.003, 0), 0.345, 0.345, 20, false, false)
		if cfg.pose == "seated" {
			mmnqAddBox(&bs.plinth, 0, standH+(p.seatTopY-standH)*0.5, -0.05, 0.38, p.seatTopY-standH, 0.36)
		} else {
			rodX := p.rAnkle.x
			rodZ := p.rAnkle.z - 0.068
			mmnqAddCylinder(&bs.metal, mmnqV(rodX, standH, rodZ), mmnqV(rodX, standH+0.36, rodZ), 0.012, 0.011, 10, true, true)
			mmnqAddCylinder(&bs.metal, mmnqV(rodX, standH+0.36, rodZ), mmnqV(p.rAnkle.x, standH+0.36, p.rAnkle.z), 0.009, 0.009, 8, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 6: Cyber (Chrome & Carbon Futuristic Boutique Mannequin with Neon Seams)
// -----------------------------------------------------------------------------

func mmnqBuildCyber(cfg mmnqNormalized, rng *mmnqRNG, bs *mmnqBuilderSet) {
	standH := 0.0
	if cfg.stand {
		standH = 0.048
	}
	p := mmnqComputePose(cfg.pose, rng, standH)
	segs := 16

	// Chrome anatomical core + dark carbon chest/pelvis armor plates.
	mmnqAddContouredTorso(&bs.body, p, segs, 1.02)
	mmnqAddStylizedHeadAndNeck(&bs.body, p, segs)

	// Carbon chest cuirass & abdominal spine plates.
	mmnqAddBox(&bs.secondary, p.chest.x, p.chest.y+0.01, p.chest.z+0.095, 0.24, 0.17, 0.065)
	mmnqAddBox(&bs.secondary, p.waist.x, p.waist.y, p.waist.z, 0.21, 0.11, 0.17)
	mmnqAddBox(&bs.secondary, p.pelvis.x, p.pelvis.y, p.pelvis.z, 0.27, 0.12, 0.19)

	// Sculpted futuristic visor & glowing neon visor strip.
	r, u, f := mmnqHeadBasis(p)
	visorCtr := p.headCtr.add(f.mul(0.088)).add(u.mul(0.012))
	mmnqAddOrientedBox(&bs.secondary, visorCtr, r, u, f, 0.155, 0.042, 0.036)
	mmnqAddOrientedBox(&bs.emissive, visorCtr.add(f.mul(0.018)), r, u, f, 0.142, 0.014, 0.012)

	// Glowing neon collarbone & torso seam lines.
	mmnqAddCylinder(&bs.emissive, p.lShoulder.add(mmnqV(0.03, 0.02, 0.07)), p.chest.add(mmnqV(0, 0.05, 0.135)), 0.006, 0.006, 8, true, true)
	mmnqAddCylinder(&bs.emissive, p.rShoulder.add(mmnqV(-0.03, 0.02, 0.07)), p.chest.add(mmnqV(0, 0.05, 0.135)), 0.006, 0.006, 8, true, true)
	mmnqAddCylinder(&bs.emissive, p.chest.add(mmnqV(0, 0.05, 0.135)), p.waist.add(mmnqV(0, 0.02, 0.095)), 0.006, 0.006, 8, true, true)

	// Articulated limbs with metallic joint rings and glowing forearm/shin seams.
	mmnqAddLimb(&bs.body, &bs.metal, p.lShoulder, p.lElbow, p.lWrist, p.lHand, 0.054, 0.040, 0.028, 0.022, segs, true)
	mmnqAddLimb(&bs.body, &bs.metal, p.rShoulder, p.rElbow, p.rWrist, p.rHand, 0.054, 0.040, 0.028, 0.022, segs, true)
	mmnqAddCylinder(&bs.emissive, p.lElbow.lerp(p.lWrist, 0.15).add(mmnqV(0, 0, 0.032)), p.lElbow.lerp(p.lWrist, 0.85).add(mmnqV(0, 0, 0.026)), 0.005, 0.005, 8, true, true)
	mmnqAddCylinder(&bs.emissive, p.rElbow.lerp(p.rWrist, 0.15).add(mmnqV(0, 0, 0.032)), p.rElbow.lerp(p.rWrist, 0.85).add(mmnqV(0, 0, 0.026)), 0.005, 0.005, 8, true, true)

	// Legs with carbon thigh/shin shells & neon seams.
	mmnqAddCylinder(&bs.body, p.lHip, p.lKnee, 0.078, 0.054, segs, true, true)
	mmnqAddCylinder(&bs.body, p.lKnee, p.lAnkle, 0.052, 0.037, segs, true, true)
	mmnqAddEllipsoid(&bs.metal, p.lKnee, 0.056, 0.056, 0.056, segs, segs/2)
	mmnqAddFoot(&bs.secondary, p.lAnkle, p.lToe, segs)
	mmnqAddCylinder(&bs.emissive, p.lKnee.lerp(p.lAnkle, 0.15).add(mmnqV(0, 0, 0.050)), p.lKnee.lerp(p.lAnkle, 0.85).add(mmnqV(0, 0, 0.040)), 0.005, 0.005, 8, true, true)

	mmnqAddCylinder(&bs.body, p.rHip, p.rKnee, 0.078, 0.054, segs, true, true)
	mmnqAddCylinder(&bs.body, p.rKnee, p.rAnkle, 0.052, 0.037, segs, true, true)
	mmnqAddEllipsoid(&bs.metal, p.rKnee, 0.056, 0.056, 0.056, segs, segs/2)
	mmnqAddFoot(&bs.secondary, p.rAnkle, p.rToe, segs)
	mmnqAddCylinder(&bs.emissive, p.rKnee.lerp(p.rAnkle, 0.15).add(mmnqV(0, 0, 0.050)), p.rKnee.lerp(p.rAnkle, 0.85).add(mmnqV(0, 0, 0.040)), 0.005, 0.005, 8, true, true)

	if cfg.stand {
		// Beveled dark-carbon & smoked-glass display plinth with glowing neon ring.
		mmnqAddCylinder(&bs.secondary, mmnqV(0, 0, 0), mmnqV(0, standH*0.58, 0), 0.36, 0.34, 24, true, true)
		mmnqAddCylinder(&bs.emissive, mmnqV(0, standH*0.56, 0), mmnqV(0, standH*0.66, 0), 0.346, 0.346, 24, false, false)
		mmnqAddCylinder(&bs.plinth, mmnqV(0, standH*0.64, 0), mmnqV(0, standH, 0), 0.33, 0.32, 24, true, true)
		if cfg.pose == "seated" {
			mmnqAddBox(&bs.secondary, 0, standH+(p.seatTopY-standH)*0.5, -0.05, 0.36, p.seatTopY-standH, 0.34)
			mmnqAddBox(&bs.emissive, 0, p.seatTopY-0.012, -0.05, 0.368, 0.010, 0.348)
		}
	}
}

// -----------------------------------------------------------------------------
// Geometry Primitives
// -----------------------------------------------------------------------------

type mmnqSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmnqSubmesh) addVertex(p, n mmnqVec, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := n.norm()
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmnqSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmnqSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func mmnqAddBox(m *mmnqSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mmnqAddOrientedBox(m, mmnqV(cx, cy, cz), mmnqV(1, 0, 0), mmnqV(0, 1, 0), mmnqV(0, 0, 1), sx, sy, sz)
}

func mmnqAddOrientedBox(m *mmnqSubmesh, ctr, right, up, fwd mmnqVec, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	r := right.norm()
	u := up.norm()
	f := fwd.norm()

	corner := func(dx, dy, dz float64) mmnqVec {
		return ctr.add(r.mul(dx * hx)).add(u.mul(dy * hy)).add(f.mul(dz * hz))
	}

	faces := [][4]mmnqVec{
		// +Z front
		{corner(-1, -1, 1), corner(1, -1, 1), corner(1, 1, 1), corner(-1, 1, 1)},
		// -Z back
		{corner(1, -1, -1), corner(-1, -1, -1), corner(-1, 1, -1), corner(1, 1, -1)},
		// +X right
		{corner(1, -1, 1), corner(1, -1, -1), corner(1, 1, -1), corner(1, 1, 1)},
		// -X left
		{corner(-1, -1, -1), corner(-1, -1, 1), corner(-1, 1, 1), corner(-1, 1, -1)},
		// +Y top
		{corner(-1, 1, 1), corner(1, 1, 1), corner(1, 1, -1), corner(-1, 1, -1)},
		// -Y bottom
		{corner(-1, -1, -1), corner(1, -1, -1), corner(1, -1, 1), corner(-1, -1, 1)},
	}
	norms := []mmnqVec{f, f.mul(-1), r, r.mul(-1), u, u.mul(-1)}

	for fi, quad := range faces {
		n := norms[fi]
		i0 := m.addVertex(quad[0], n, 0, 0)
		i1 := m.addVertex(quad[1], n, 1, 0)
		i2 := m.addVertex(quad[2], n, 1, 1)
		i3 := m.addVertex(quad[3], n, 0, 1)
		m.addQuad(i0, i1, i2, i3)
	}
}

func mmnqAddCylinder(m *mmnqSubmesh, p0, p1 mmnqVec, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	h := axis.len()
	if h < mmnqNormalEps || segs < 3 {
		return
	}
	right, up, fwd := mmnqBasisFromUp(axis)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := right.mul(ca).add(fwd.mul(sa))
		n := radDir.add(up.mul(slope)).norm()
		ring0[i] = m.addVertex(p0.add(radDir.mul(r0)), n, t, 0)
		ring1[i] = m.addVertex(p1.add(radDir.mul(r1)), n, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > mmnqNormalEps {
		nDown := up.mul(-1)
		cIdx := m.addVertex(p0, nDown, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := right.mul(ca).add(fwd.mul(sa))
			capVerts[i] = m.addVertex(p0.add(radDir.mul(r0)), nDown, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > mmnqNormalEps {
		cIdx := m.addVertex(p1, up, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := right.mul(ca).add(fwd.mul(sa))
			capVerts[i] = m.addVertex(p1.add(radDir.mul(r1)), up, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

func mmnqAddEllipsoid(m *mmnqSubmesh, ctr mmnqVec, rx, ry, rz float64, uSegs, vSegs int) {
	mmnqAddOrientedEllipsoid(m, ctr, mmnqV(1, 0, 0), mmnqV(0, 1, 0), mmnqV(0, 0, 1), rx, ry, rz, uSegs, vSegs)
}

func mmnqAddOrientedEllipsoid(m *mmnqSubmesh, ctr, right, up, fwd mmnqVec, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 6 {
		uSegs = 6
	}
	if vSegs < 4 {
		vSegs = 4
	}
	r := right.norm()
	u := up.norm()
	f := fwd.norm()

	grid := make([][]uint32, vSegs+1)
	for iv := 0; iv <= vSegs; iv++ {
		vt := float64(iv) / float64(vSegs)
		phi := (vt - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		row := make([]uint32, uSegs+1)
		for iu := 0; iu <= uSegs; iu++ {
			ut := float64(iu) / float64(uSegs)
			theta := ut * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			lx, ly, lz := cp*ct, sp, cp*st
			pos := ctr.add(r.mul(lx * rx)).add(u.mul(ly * ry)).add(f.mul(lz * rz))
			n := r.mul(lx / math.Max(rx, 1e-6)).add(u.mul(ly / math.Max(ry, 1e-6))).add(f.mul(lz / math.Max(rz, 1e-6))).norm()
			row[iu] = m.addVertex(pos, n, ut, vt)
		}
		grid[iv] = row
	}
	for iv := 0; iv < vSegs; iv++ {
		for iu := 0; iu < uSegs; iu++ {
			a := grid[iv][iu]
			b := grid[iv][iu+1]
			c := grid[iv+1][iu+1]
			d := grid[iv+1][iu]
			m.addQuad(a, b, c, d)
		}
	}
}

func mmnqRingPoint(r mmnqRing, ca, sa float64) mmnqVec {
	z := sa * r.rz
	if sa > 0 && r.frontBoost > 0 {
		z += r.frontBoost * sa * sa
	}
	return mmnqV(r.center.x+ca*r.rx, r.center.y, r.center.z+z)
}

func mmnqAddLoftRings(m *mmnqSubmesh, rings []mmnqRing, segs int, capBot, capTop bool) {
	if len(rings) < 2 || segs < 3 {
		return
	}
	rows := make([][]uint32, len(rings))
	pts := make([][]mmnqVec, len(rings))
	for ri, r := range rings {
		pts[ri] = make([]mmnqVec, segs+1)
		for si := 0; si <= segs; si++ {
			ang := float64(si) / float64(segs) * 2.0 * math.Pi
			pts[ri][si] = mmnqRingPoint(r, math.Cos(ang), math.Sin(ang))
		}
	}

	for ri := range rings {
		rows[ri] = make([]uint32, segs+1)
		v := float64(ri) / float64(len(rings)-1)
		for si := 0; si <= segs; si++ {
			u := float64(si) / float64(segs)
			// Estimate smooth normal from ring neighbors.
			prevS := (si - 1 + segs) % segs
			nextS := (si + 1) % segs
			tU := pts[ri][nextS].sub(pts[ri][prevS])
			var tV mmnqVec
			switch {
			case ri == 0:
				tV = pts[1][si].sub(pts[0][si])
			case ri == len(rings)-1:
				tV = pts[ri][si].sub(pts[ri-1][si])
			default:
				tV = pts[ri+1][si].sub(pts[ri-1][si])
			}
			n := tU.cross(tV).norm()
			// Ensure normal points outward from ring center.
			out := pts[ri][si].sub(rings[ri].center)
			if n.dot(out) < 0 {
				n = n.mul(-1)
			}
			rows[ri][si] = m.addVertex(pts[ri][si], n, u, v)
		}
	}

	for ri := 0; ri < len(rings)-1; ri++ {
		for si := 0; si < segs; si++ {
			m.addQuad(rows[ri][si], rows[ri+1][si], rows[ri+1][si+1], rows[ri][si+1])
		}
	}

	if capBot {
		r := rings[0]
		nDown := mmnqV(0, -1, 0)
		cIdx := m.addVertex(r.center, nDown, 0.5, 0.5)
		ringV := make([]uint32, segs+1)
		for si := 0; si <= segs; si++ {
			ang := float64(si) / float64(segs) * 2.0 * math.Pi
			ringV[si] = m.addVertex(pts[0][si], nDown, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for si := 0; si < segs; si++ {
			m.addTri(cIdx, ringV[si], ringV[si+1])
		}
	}
	if capTop {
		r := rings[len(rings)-1]
		nUp := mmnqV(0, 1, 0)
		cIdx := m.addVertex(r.center, nUp, 0.5, 0.5)
		ringV := make([]uint32, segs+1)
		for si := 0; si <= segs; si++ {
			ang := float64(si) / float64(segs) * 2.0 * math.Pi
			ringV[si] = m.addVertex(pts[len(rings)-1][si], nUp, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for si := 0; si < segs; si++ {
			m.addTri(cIdx, ringV[si+1], ringV[si])
		}
	}
}

func mmnqAddLatheY(m *mmnqSubmesh, yBase float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := make([]mmnqRing, len(profile))
	for i, pt := range profile {
		r := math.Max(pt[0], 1e-4)
		rings[i] = mmnqRing{
			center: mmnqV(0, yBase+pt[1], 0),
			rx:     r,
			rz:     r,
		}
	}
	mmnqAddLoftRings(m, rings, segs, true, true)
}

func mmnqAddQuarteredTarget(yellowMesh, blackMesh *mmnqSubmesh, ctr, normal, up mmnqVec, radius, thickness float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	// Make segs divisible by 4 so each quadrant has exact integer steps.
	quadSteps := segs / 4
	if quadSteps < 2 {
		quadSteps = 2
	}
	n := normal.norm()
	r := up.cross(n)
	if r.len() < 1e-5 {
		r, _, _ = mmnqBasisFromUp(n)
	} else {
		r = r.norm()
	}
	u := n.cross(r).norm()

	front := ctr.add(n.mul(thickness * 0.5))
	back := ctr.add(n.mul(-thickness * 0.5))

	for q := 0; q < 4; q++ {
		dst := yellowMesh
		if q%2 == 1 {
			dst = blackMesh
		}
		aStart := float64(q) * math.Pi * 0.5
		aStep := (math.Pi * 0.5) / float64(quadSteps)

		cFront := dst.addVertex(front, n, 0.5, 0.5)
		cBack := dst.addVertex(back, n.mul(-1), 0.5, 0.5)

		for s := 0; s < quadSteps; s++ {
			a0 := aStart + float64(s)*aStep
			a1 := aStart + float64(s+1)*aStep
			d0 := r.mul(math.Cos(a0)).add(u.mul(math.Sin(a0)))
			d1 := r.mul(math.Cos(a1)).add(u.mul(math.Sin(a1)))

			f0 := dst.addVertex(front.add(d0.mul(radius)), n, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			f1 := dst.addVertex(front.add(d1.mul(radius)), n, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			dst.addTri(cFront, f0, f1)

			b0 := dst.addVertex(back.add(d0.mul(radius)), n.mul(-1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			b1 := dst.addVertex(back.add(d1.mul(radius)), n.mul(-1), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			dst.addTri(cBack, b1, b0)

			// Outer rim strip.
			sf0 := dst.addVertex(front.add(d0.mul(radius)), d0, float64(s)/float64(quadSteps), 1)
			sf1 := dst.addVertex(front.add(d1.mul(radius)), d1, float64(s+1)/float64(quadSteps), 1)
			sb0 := dst.addVertex(back.add(d0.mul(radius)), d0, float64(s)/float64(quadSteps), 0)
			sb1 := dst.addVertex(back.add(d1.mul(radius)), d1, float64(s+1)/float64(quadSteps), 0)
			dst.addQuad(sb0, sb1, sf1, sf0)
		}
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG, Color & Atomic I/O
// -----------------------------------------------------------------------------

type mmnqRNG struct {
	state uint64
}

func mmnqNewRNG(seed int64) *mmnqRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mmnqRNG{state: s}
}

func (r *mmnqRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mmnqRNG) float64() float64 {
	return float64(r.next()>>11) / float64(uint64(1)<<53)
}

func mmnqSrgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mmnqHexToLinear(hexStr string) [3]float32 {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) != 6 {
		return [3]float32{0.8, 0.8, 0.8}
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float32{0.8, 0.8, 0.8}
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mmnqSrgbToLinear(r)),
		float32(mmnqSrgbToLinear(g)),
		float32(mmnqSrgbToLinear(b)),
	}
}

func mmnqCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mmnqWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mannequin-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
