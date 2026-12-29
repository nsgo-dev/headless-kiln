package meshst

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

var MeshstreetcarCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshstreetcar",
	Summary: "Generate procedural streetcar and urban tram GLBs (vintage, euro, modern, doubledecker, cyber, wrecked), and detailed tramcars: a modern low-floor tram, a Lisbon tram and a double-deck tram with pantographs",
	Define:  mstrcDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"modern-lowfloor", "modern"}, {"lisbon", "lisbon"}, {"doubledeck-pantograph", "doubledeck"}},
	Command: mtrmcCommand,
})

const (
	mstrcDefaultPreset = "vintage"
	mstrcDefaultScale  = 1.0
	mstrcDefaultSeed   = int64(1)

	mstrcWheelSegs = 18
	mstrcPoleSegs  = 10
)

type mstrcMatKind int

const (
	mstrcMatBody mstrcMatKind = iota
	mstrcMatRoof
	mstrcMatWindow
	mstrcMatBrass
	mstrcMatHeadlight
	mstrcMatBogie
	mstrcMatPantograph
	mstrcMatTracks
	mstrcMatRails
	mstrcMatCount
)

type mstrcOptions struct {
	Preset     string
	Scale      float64
	Pantograph bool
	Tracks     bool
	Lit        bool
	Color      string
	Seed       int64
}

type mstrcReport struct {
	Output     string     `json:"output"`
	Preset     string     `json:"preset"`
	Color      string     `json:"color"`
	Scale      float64    `json:"scale"`
	Pantograph bool       `json:"pantograph"`
	Tracks     bool       `json:"tracks"`
	Lit        bool       `json:"lit"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"bounds_min"`
	BoundsMax  [3]float64 `json:"bounds_max"`
	Size       [3]float64 `json:"size"`
	Bytes      int        `json:"bytes"`
}

type mstrcResult struct {
	clikit.Result
	mstrcReport
}

type mstrcPalette struct {
	bodyColor      [3]float32
	bodyRough      float32
	bodyMetal      float32
	roofColor      [3]float32
	roofRough      float32
	roofMetal      float32
	windowColor    [3]float32
	windowEmissive [3]float32
	windowRough    float32
	windowMetal    float32
	brassColor     [3]float32
	brassRough     float32
	brassMetal     float32
	lightColor     [3]float32
	lightEmissive  [3]float32
	bogieColor     [3]float32
	pantoColor     [3]float32
	tracksColor    [3]float32
	railsColor     [3]float32
}

type mstrcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mstrcBuilder struct {
	parts [mstrcMatCount]*mstrcSubmesh
	rng   mstrcRNG
}

type mstrcRNG struct {
	state uint64
}

func mstrcNewRNG(seed int64) mstrcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return mstrcRNG{state: s}
}

func (r *mstrcRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mstrcRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mstrcRNG) signed(amp float64) float64 {
	return (r.float64()*2.0 - 1.0) * amp
}

func mstrcNewBuilder(seed int64) *mstrcBuilder {
	b := &mstrcBuilder{rng: mstrcNewRNG(seed)}
	for i := range b.parts {
		b.parts[i] = &mstrcSubmesh{}
	}
	return b
}

func mstrcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		preset     string
		scale      float64
		pantograph bool
		tracks     bool
		lit        bool
		color      string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mstrcDefaultPreset, "streetcar `style`: vintage, euro, modern, doubledecker, cyber, or wrecked")
	fs.Float64Var(&scale, "scale", mstrcDefaultScale, "uniform `scale` factor (> 0)")
	fs.BoolVar(&pantograph, "pantograph", true, "include roof overhead pantograph or trolley pole")
	fs.BoolVar(&tracks, "tracks", false, "include cobblestone/asphalt embedded steel tram rails beneath")
	fs.BoolVar(&lit, "lit", false, "include glowing headlights and warm interior window glow")
	fs.StringVar(&color, "color", "", "body `color` scheme override: crimson, yellow, blue, green, or cyber (empty uses style default)")
	fs.Int64Var(&seed, "seed", mstrcDefaultSeed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh streetcar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh streetcar needs -o <output.glb>")
		}
		if strings.ToLower(filepath.Ext(outPath)) != ".glb" {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		if !mstrcValidPreset(presetNorm) {
			return clikit.Usagef("-style must be vintage, euro, modern, doubledecker, cyber, or wrecked, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		colorNorm := strings.ToLower(strings.TrimSpace(color))
		if colorNorm != "" && !mstrcValidColor(colorNorm) {
			return clikit.Usagef("-color must be crimson, yellow, blue, green, or cyber, got %q", color)
		}

		opts := mstrcOptions{
			Preset:     presetNorm,
			Scale:      scale,
			Pantograph: pantograph,
			Tracks:     tracks,
			Lit:        lit,
			Color:      colorNorm,
			Seed:       seed,
		}

		rep, err := mstrcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mstrcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshstreetcar"},
			mstrcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mstrcValidPreset(p string) bool {
	switch p {
	case "vintage", "euro", "modern", "doubledecker", "cyber", "wrecked":
		return true
	default:
		return false
	}
}

func mstrcValidColor(c string) bool {
	switch c {
	case "crimson", "yellow", "blue", "green", "cyber":
		return true
	default:
		return false
	}
}

func mstrcPresetDefaultColor(preset string) string {
	switch preset {
	case "vintage":
		return "crimson"
	case "euro":
		return "yellow"
	case "modern":
		return "blue"
	case "doubledecker":
		return "green"
	case "cyber":
		return "cyber"
	case "wrecked":
		return "crimson"
	default:
		return "crimson"
	}
}

func mstrcResolvePalette(opts mstrcOptions) (mstrcPalette, string) {
	colorName := opts.Color
	if colorName == "" {
		colorName = mstrcPresetDefaultColor(opts.Preset)
	}

	pal := mstrcPalette{
		bodyRough:   0.42,
		bodyMetal:   0.18,
		roofColor:   [3]float32{0.86, 0.80, 0.66},
		roofRough:   0.52,
		roofMetal:   0.12,
		windowColor: [3]float32{0.08, 0.12, 0.16},
		windowRough: 0.14,
		windowMetal: 0.10,
		brassColor:  [3]float32{0.78, 0.60, 0.22},
		brassRough:  0.28,
		brassMetal:  0.88,
		lightColor:  [3]float32{0.88, 0.84, 0.72},
		bogieColor:  [3]float32{0.14, 0.15, 0.17},
		pantoColor:  [3]float32{0.22, 0.23, 0.26},
		tracksColor: [3]float32{0.26, 0.25, 0.24},
		railsColor:  [3]float32{0.52, 0.54, 0.57},
	}

	switch colorName {
	case "crimson":
		pal.bodyColor = [3]float32{0.56, 0.08, 0.07}
		pal.roofColor = [3]float32{0.88, 0.82, 0.68}
	case "yellow":
		pal.bodyColor = [3]float32{0.84, 0.64, 0.08}
		pal.roofColor = [3]float32{0.92, 0.90, 0.84}
	case "blue":
		pal.bodyColor = [3]float32{0.10, 0.30, 0.62}
		pal.roofColor = [3]float32{0.76, 0.80, 0.85}
	case "green":
		pal.bodyColor = [3]float32{0.08, 0.32, 0.18}
		pal.roofColor = [3]float32{0.86, 0.83, 0.72}
	case "cyber":
		pal.bodyColor = [3]float32{0.10, 0.12, 0.18}
		pal.roofColor = [3]float32{0.18, 0.21, 0.28}
		pal.brassColor = [3]float32{0.08, 0.82, 0.92}
	}

	switch opts.Preset {
	case "vintage":
		pal.bodyRough = 0.44
		pal.bodyMetal = 0.12
	case "euro":
		pal.bodyRough = 0.34
		pal.bodyMetal = 0.22
		pal.brassColor = [3]float32{0.74, 0.76, 0.78}
		pal.brassRough = 0.24
		pal.brassMetal = 0.90
	case "modern":
		pal.bodyRough = 0.26
		pal.bodyMetal = 0.45
		pal.roofRough = 0.30
		pal.roofMetal = 0.55
		pal.brassColor = [3]float32{0.78, 0.82, 0.86}
		pal.brassRough = 0.22
		pal.brassMetal = 0.92
		pal.tracksColor = [3]float32{0.20, 0.21, 0.22}
	case "doubledecker":
		pal.bodyRough = 0.38
		pal.bodyMetal = 0.20
	case "cyber":
		pal.bodyRough = 0.24
		pal.bodyMetal = 0.62
		pal.roofRough = 0.28
		pal.roofMetal = 0.68
		pal.windowColor = [3]float32{0.04, 0.09, 0.14}
		pal.lightColor = [3]float32{0.12, 0.92, 1.00}
		pal.lightEmissive = [3]float32{0.16, 0.95, 1.10}
		pal.tracksColor = [3]float32{0.12, 0.13, 0.16}
		pal.railsColor = [3]float32{0.34, 0.62, 0.72}
	case "wrecked":
		// Oxidized, faded, heavily weathered surface.
		pal.bodyColor = [3]float32{
			pal.bodyColor[0]*0.45 + 0.18,
			pal.bodyColor[1]*0.40 + 0.10,
			pal.bodyColor[2]*0.35 + 0.06,
		}
		pal.bodyRough = 0.88
		pal.bodyMetal = 0.24
		pal.roofColor = [3]float32{0.44, 0.38, 0.32}
		pal.roofRough = 0.90
		pal.roofMetal = 0.18
		pal.brassColor = [3]float32{0.42, 0.34, 0.22}
		pal.brassRough = 0.72
		pal.brassMetal = 0.52
		pal.bogieColor = [3]float32{0.24, 0.16, 0.12}
		pal.pantoColor = [3]float32{0.28, 0.19, 0.14}
		pal.railsColor = [3]float32{0.34, 0.24, 0.18}
	}

	if opts.Lit {
		if opts.Preset == "cyber" {
			pal.windowColor = [3]float32{0.22, 0.72, 0.86}
			pal.windowEmissive = [3]float32{0.35, 1.40, 1.80}
			pal.lightColor = [3]float32{0.35, 0.96, 1.00}
			pal.lightEmissive = [3]float32{0.60, 2.40, 2.80}
		} else {
			pal.windowColor = [3]float32{0.96, 0.76, 0.38}
			pal.windowEmissive = [3]float32{1.55, 1.05, 0.42}
			pal.lightColor = [3]float32{1.00, 0.94, 0.78}
			pal.lightEmissive = [3]float32{2.60, 2.25, 1.45}
		}
	}

	return pal, colorName
}

func mstrcBuildBuilt(opts mstrcOptions) (*scenemodel.Built, mstrcReport, error) {
	b := mstrcNewBuilder(opts.Seed)
	pal, colorName := mstrcResolvePalette(opts)

	railTopY := 0.0
	if opts.Tracks {
		railTopY = 0.16
	}

	switch opts.Preset {
	case "vintage":
		mstrcBuildVintage(b, opts, railTopY)
	case "euro":
		mstrcBuildEuro(b, opts, railTopY)
	case "modern":
		mstrcBuildModern(b, opts, railTopY)
	case "doubledecker":
		mstrcBuildDoubleDecker(b, opts, railTopY)
	case "cyber":
		mstrcBuildCyber(b, opts, railTopY)
	case "wrecked":
		mstrcBuildWrecked(b, opts, railTopY)
	default:
		return nil, mstrcReport{}, fmt.Errorf("gen mesh streetcar: unknown style %q", opts.Preset)
	}

	// Ground all vertices cleanly on Y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range b.parts {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mstrcReport{}, errors.New("gen mesh streetcar: generated empty mesh")
	}

	s := float32(opts.Scale)
	shiftY := float32(-minY)
	minB := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxB := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sm := range b.parts {
		for i := range sm.positions {
			p := sm.positions[i]
			p.X *= s
			p.Y = (p.Y + shiftY) * s
			p.Z *= s
			sm.positions[i] = p

			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < minB[0] {
				minB[0] = px
			}
			if py < minB[1] {
				minB[1] = py
			}
			if pz < minB[2] {
				minB[2] = pz
			}
			if px > maxB[0] {
				maxB[0] = px
			}
			if py > maxB[1] {
				maxB[1] = py
			}
			if pz > maxB[2] {
				maxB[2] = pz
			}
		}
	}

	matDefs := [mstrcMatCount]scenemodel.Material{
		mstrcMatBody: {
			Name:      "streetcar_body",
			BaseColor: math3d.Vec4{X: pal.bodyColor[0], Y: pal.bodyColor[1], Z: pal.bodyColor[2], W: 1},
			Roughness: pal.bodyRough,
			Metallic:  pal.bodyMetal,
		},
		mstrcMatRoof: {
			Name:      "streetcar_roof",
			BaseColor: math3d.Vec4{X: pal.roofColor[0], Y: pal.roofColor[1], Z: pal.roofColor[2], W: 1},
			Roughness: pal.roofRough,
			Metallic:  pal.roofMetal,
		},
		mstrcMatWindow: {
			Name:      "streetcar_window",
			BaseColor: math3d.Vec4{X: pal.windowColor[0], Y: pal.windowColor[1], Z: pal.windowColor[2], W: 1},
			Emissive:  math3d.Vec3{X: pal.windowEmissive[0], Y: pal.windowEmissive[1], Z: pal.windowEmissive[2]},
			Roughness: pal.windowRough,
			Metallic:  pal.windowMetal,
		},
		mstrcMatBrass: {
			Name:      "streetcar_brass",
			BaseColor: math3d.Vec4{X: pal.brassColor[0], Y: pal.brassColor[1], Z: pal.brassColor[2], W: 1},
			Roughness: pal.brassRough,
			Metallic:  pal.brassMetal,
		},
		mstrcMatHeadlight: {
			Name:      "streetcar_headlight",
			BaseColor: math3d.Vec4{X: pal.lightColor[0], Y: pal.lightColor[1], Z: pal.lightColor[2], W: 1},
			Emissive:  math3d.Vec3{X: pal.lightEmissive[0], Y: pal.lightEmissive[1], Z: pal.lightEmissive[2]},
			Roughness: 0.16,
			Metallic:  0.08,
		},
		mstrcMatBogie: {
			Name:      "streetcar_bogie",
			BaseColor: math3d.Vec4{X: pal.bogieColor[0], Y: pal.bogieColor[1], Z: pal.bogieColor[2], W: 1},
			Roughness: 0.58,
			Metallic:  0.76,
		},
		mstrcMatPantograph: {
			Name:      "streetcar_pantograph",
			BaseColor: math3d.Vec4{X: pal.pantoColor[0], Y: pal.pantoColor[1], Z: pal.pantoColor[2], W: 1},
			Roughness: 0.42,
			Metallic:  0.84,
		},
		mstrcMatTracks: {
			Name:      "streetcar_tracks",
			BaseColor: math3d.Vec4{X: pal.tracksColor[0], Y: pal.tracksColor[1], Z: pal.tracksColor[2], W: 1},
			Roughness: 0.90,
			Metallic:  0.04,
		},
		mstrcMatRails: {
			Name:      "streetcar_rails",
			BaseColor: math3d.Vec4{X: pal.railsColor[0], Y: pal.railsColor[1], Z: pal.railsColor[2], W: 1},
			Roughness: 0.34,
			Metallic:  0.88,
		},
	}

	root := scene3d.NewNode("main")
	objName := "streetcar_" + opts.Preset
	node := scene3d.NewNode(objName)
	if err := root.AddChild(node); err != nil {
		return nil, mstrcReport{}, fmt.Errorf("gen mesh streetcar: build scene graph: %w", err)
	}

	var (
		parts      []scenemodel.Part
		matNames   []string
		totalVerts int
		totalTris  int
	)
	nextID := uint32(0)
	for i := mstrcMatKind(0); i < mstrcMatCount; i++ {
		sm := b.parts[i]
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   matDefs[i],
		})
		matNames = append(matNames, matDefs[i].Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	built := &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{
			objName: node,
		},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: objName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mstrcReport{
		Preset:     opts.Preset,
		Color:      colorName,
		Scale:      opts.Scale,
		Pantograph: opts.Pantograph,
		Tracks:     opts.Tracks,
		Lit:        opts.Lit,
		Seed:       opts.Seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  [3]float64{mstrcCleanZero(minB[0]), mstrcCleanZero(minB[1]), mstrcCleanZero(minB[2])},
		BoundsMax:  [3]float64{mstrcCleanZero(maxB[0]), mstrcCleanZero(maxB[1]), mstrcCleanZero(maxB[2])},
		Size: [3]float64{
			mstrcCleanZero(maxB[0] - minB[0]),
			mstrcCleanZero(maxB[1] - minB[1]),
			mstrcCleanZero(maxB[2] - minB[2]),
		},
	}
	return built, rep, nil
}

func mstrcWriteGLB(outPath string, opts mstrcOptions) (mstrcReport, error) {
	built, rep, err := mstrcBuildBuilt(opts)
	if err != nil {
		return mstrcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mstrcReport{}, fmt.Errorf("gen mesh streetcar: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mstrcReport{}, fmt.Errorf("gen mesh streetcar: create output directory: %w", err)
	}
	if err := mstrcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mstrcReport{}, fmt.Errorf("gen mesh streetcar: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mstrcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshstreetcar-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}

// --- Preset 1: Vintage 1920s San Francisco Cable Car / Historic Trolley ---

func mstrcBuildVintage(b *mstrcBuilder, opts mstrcOptions, baseY float64) {
	const (
		totalLen  = 9.2
		saloonLen = 5.0
		width     = 2.42
		gauge     = 1.435
		wheelR    = 0.34
		floorY    = 0.78
		beltY     = 1.62
		eaveY     = 2.66
		clereTopY = 3.18
	)

	if opts.Tracks {
		mstrcAddTracks(b, totalLen+3.2, width+1.4, gauge, baseY, false)
	}

	// Twin 4-wheel steel bogie trucks.
	mstrcAddBogieTruck(b, 2.35, baseY, gauge, wheelR, 1.55)
	mstrcAddBogieTruck(b, -2.35, baseY, gauge, wheelR, 1.55)

	// Underframe chassis sill and running boards.
	mstrcAddBox(b.parts[mstrcMatBogie], [3]float64{0, baseY + floorY - 0.14, 0}, [3]float64{width - 0.18, 0.18, totalLen - 0.3})
	mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{0, baseY + floorY, 0}, [3]float64{width, 0.10, totalLen})
	// Side step boards along open platforms.
	for _, side := range []float64{-1, 1} {
		mstrcAddBox(b.parts[mstrcMatBogie], [3]float64{side * (width*0.5 + 0.08), baseY + 0.42, 0}, [3]float64{0.18, 0.05, totalLen - 0.6})
	}

	// Enclosed center passenger saloon: lower waist panels, cream upper pillars, recessed windows.
	saloonHalf := saloonLen * 0.5
	lowerH := beltY - floorY
	mstrcAddBox(b.parts[mstrcMatBody], [3]float64{0, baseY + floorY + lowerH*0.5, 0}, [3]float64{width, lowerH, saloonLen})
	// Decorative mahogany belt molding.
	mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{0, baseY + beltY, 0}, [3]float64{width + 0.05, 0.09, saloonLen + 0.06})

	// Upper saloon recessed window core + cream corner/bay pillars.
	winH := eaveY - beltY - 0.12
	winCenterY := baseY + beltY + 0.04 + winH*0.5
	mstrcAddBox(b.parts[mstrcMatWindow], [3]float64{0, winCenterY, 0}, [3]float64{width - 0.10, winH, saloonLen - 0.14})
	// Header frieze above windows.
	mstrcAddBox(b.parts[mstrcMatBody], [3]float64{0, baseY + eaveY - 0.06, 0}, [3]float64{width + 0.02, 0.16, saloonLen + 0.04})

	// Vertical cream window mullions (5 bays per side) + end bulkheads.
	const bays = 5
	for i := 0; i <= bays; i++ {
		z := -saloonHalf + float64(i)*(saloonLen/float64(bays))
		pillarZ := 0.12
		if i == 0 || i == bays {
			pillarZ = 0.18
		}
		for _, side := range []float64{-1, 1} {
			mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{side * (width*0.5 - 0.03), winCenterY, z}, [3]float64{0.10, winH + 0.04, pillarZ})
		}
	}
	// Saloon front/rear bulkhead walls with doorway framing.
	for _, end := range []float64{-1, 1} {
		bz := end * saloonHalf
		for _, side := range []float64{-1, 1} {
			mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{side * (width * 0.33), winCenterY, bz}, [3]float64{width * 0.30, winH + 0.04, 0.10})
		}
	}

	// Open front & rear end platforms: curved dash aprons, outward-facing wooden benches, brass grab poles, cowcatchers, headlights.
	for _, end := range []float64{-1, 1} {
		platStart := end * saloonHalf
		platEnd := end * (totalLen * 0.5)
		platMid := (platStart + platEnd) * 0.5
		platLen := math.Abs(platEnd - platStart)

		// Curved/beveled front dash apron.
		dashY := baseY + floorY + 0.44
		mstrcAddBox(b.parts[mstrcMatBody], [3]float64{0, dashY, platEnd - end*0.08}, [3]float64{width - 0.22, 0.88, 0.14})
		mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{0, dashY + 0.44, platEnd - end*0.08}, [3]float64{width - 0.18, 0.07, 0.18})

		// Wooden outward-facing benches on open platforms.
		for _, side := range []float64{-1, 1} {
			// Seat bench
			mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{side * (width*0.5 - 0.34), baseY + floorY + 0.42, platMid}, [3]float64{0.42, 0.07, platLen - 0.45})
			// Seat backrest
			mstrcAddBox(b.parts[mstrcMatBody], [3]float64{side * (width*0.5 - 0.56), baseY + floorY + 0.72, platMid}, [3]float64{0.08, 0.52, platLen - 0.48})
		}

		// Brass vertical grab poles connecting platform floor to canopy roof.
		for _, side := range []float64{-1, 1} {
			for _, frac := range []float64{0.25, 0.65, 0.94} {
				pz := platStart + (platEnd-platStart)*frac
				px := side * (width*0.5 - 0.10)
				mstrcAddCylinder(b.parts[mstrcMatBrass],
					[3]float64{px, baseY + floorY + 0.04, pz},
					[3]float64{px, baseY + eaveY + 0.02, pz},
					0.024, 0.024, mstrcPoleSegs, true, true)
			}
		}

		// Central round headlight with brass bezel.
		hlZ := platEnd + end*0.03
		hlY := baseY + floorY + 0.56
		mstrcAddCylinder(b.parts[mstrcMatBrass],
			[3]float64{0, hlY, hlZ - end*0.08},
			[3]float64{0, hlY, hlZ + end*0.05},
			0.17, 0.19, mstrcWheelSegs, true, true)
		mstrcAddCylinder(b.parts[mstrcMatHeadlight],
			[3]float64{0, hlY, hlZ + end*0.03},
			[3]float64{0, hlY, hlZ + end*0.07},
			0.145, 0.145, mstrcWheelSegs, true, true)

		// Slatted steel cowcatcher fender below the dash.
		mstrcAddCowcatcher(b, end, platEnd, baseY+0.20, width*0.72)

		// Brass roof bell hanging beneath canopy overhang.
		mstrcAddCylinder(b.parts[mstrcMatBrass],
			[3]float64{0, baseY + eaveY - 0.02, platEnd - end*0.30},
			[3]float64{0, baseY + eaveY - 0.20, platEnd - end*0.30},
			0.04, 0.11, 12, true, true)
	}

	// Main arched canopy roof extending over both open platforms.
	mstrcAddArchedRoof(b.parts[mstrcMatRoof], 0, baseY+eaveY, width+0.18, totalLen+0.36, 0.22, 8)

	// Clerestory monitor roof with upper ventilation glass strips.
	clereLen := saloonLen + 1.4
	clereW := width * 0.56
	clereBaseY := baseY + eaveY + 0.18
	clereH := clereTopY - eaveY - 0.24
	mstrcAddBox(b.parts[mstrcMatWindow], [3]float64{0, clereBaseY + clereH*0.5, 0}, [3]float64{clereW - 0.06, clereH, clereLen - 0.12})
	// Clerestory corner/side posts.
	for i := 0; i <= 4; i++ {
		z := -clereLen*0.5 + float64(i)*(clereLen/4.0)
		for _, side := range []float64{-1, 1} {
			mstrcAddBox(b.parts[mstrcMatBody], [3]float64{side * (clereW * 0.5), clereBaseY + clereH*0.5, z}, [3]float64{0.07, clereH + 0.04, 0.10})
		}
	}
	mstrcAddArchedRoof(b.parts[mstrcMatRoof], 0, clereBaseY+clereH, clereW+0.22, clereLen+0.28, 0.14, 6)

	if opts.Pantograph {
		mstrcAddPantographDiamond(b, 0, baseY+clereTopY+0.14, 1.35, 1.25)
	}
}

// --- Preset 2: European Yellow-and-White City Tram (Lisbon / Prague) ---

func mstrcBuildEuro(b *mstrcBuilder, opts mstrcOptions, baseY float64) {
	const (
		totalLen = 10.8
		width    = 2.36
		gauge    = 1.435
		wheelR   = 0.35
		floorY   = 0.72
		beltY    = 1.56
		eaveY    = 2.74
		roofTopY = 3.06
	)

	if opts.Tracks {
		mstrcAddTracks(b, totalLen+3.2, width+1.4, gauge, baseY, false)
	}

	mstrcAddBogieTruck(b, 3.0, baseY, gauge, wheelR, 1.65)
	mstrcAddBogieTruck(b, -3.0, baseY, gauge, wheelR, 1.65)

	// Underframe & side skirts.
	mstrcAddBox(b.parts[mstrcMatBogie], [3]float64{0, baseY + floorY - 0.16, 0}, [3]float64{width - 0.14, 0.22, totalLen - 0.5})

	// Lower yellow carbody with chamfered end noses.
	lowerH := beltY - floorY
	mstrcAddBox(b.parts[mstrcMatBody], [3]float64{0, baseY + floorY + lowerH*0.5, 0}, [3]float64{width, lowerH, totalLen - 0.6})
	// Tapered front/rear noses.
	for _, end := range []float64{-1, 1} {
		nz := end * (totalLen*0.5 - 0.16)
		mstrcAddBox(b.parts[mstrcMatBody], [3]float64{0, baseY + floorY + lowerH*0.5, nz}, [3]float64{width - 0.32, lowerH, 0.34})
		// Chrome bumper bar + coupler stub.
		mstrcAddBox(b.parts[mstrcMatBrass], [3]float64{0, baseY + floorY + 0.08, end * (totalLen*0.5 + 0.04)}, [3]float64{width - 0.44, 0.12, 0.12})
		mstrcAddCylinder(b.parts[mstrcMatBogie],
			[3]float64{0, baseY + floorY - 0.06, end * (totalLen * 0.5)},
			[3]float64{0, baseY + floorY - 0.06, end * (totalLen*0.5 + 0.34)},
			0.06, 0.08, 10, true, true)
	}

	// Crisp cream/white belt stripe.
	mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{0, baseY + beltY + 0.04, 0}, [3]float64{width + 0.03, 0.10, totalLen - 0.45})

	// Upper window band (recessed glass core + cream pillars).
	winH := eaveY - beltY - 0.18
	winY := baseY + beltY + 0.08 + winH*0.5
	mstrcAddBox(b.parts[mstrcMatWindow], [3]float64{0, winY, 0}, [3]float64{width - 0.08, winH, totalLen - 0.34})

	// Side window mullions (7 bays) + bi-fold door frames on +X side.
	const bays = 7
	usableLen := totalLen - 1.2
	for i := 0; i <= bays; i++ {
		z := -usableLen*0.5 + float64(i)*(usableLen/float64(bays))
		for _, side := range []float64{-1, 1} {
			mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{side * (width*0.5 - 0.02), winY, z}, [3]float64{0.09, winH + 0.06, 0.14})
		}
	}
	// Bi-fold passenger doors on +X side (front and rear bays) with recessed step wells.
	for _, dz := range []float64{-3.1, 3.1} {
		mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{width*0.5 + 0.01, baseY + floorY + 0.95, dz}, [3]float64{0.06, 1.88, 1.08})
		mstrcAddBox(b.parts[mstrcMatWindow], [3]float64{width*0.5 + 0.03, winY, dz - 0.24}, [3]float64{0.04, winH * 0.84, 0.38})
		mstrcAddBox(b.parts[mstrcMatWindow], [3]float64{width*0.5 + 0.03, winY, dz + 0.24}, [3]float64{0.04, winH * 0.84, 0.38})
		mstrcAddBox(b.parts[mstrcMatBogie], [3]float64{width*0.5 - 0.08, baseY + floorY - 0.16, dz}, [3]float64{0.26, 0.08, 1.06})
	}

	// Front & rear 3-pane windshield mullions, dual round headlights, and destination headboard.
	for _, end := range []float64{-1, 1} {
		ez := end * (totalLen*0.5 - 0.14)
		for _, sx := range []float64{-0.96, -0.34, 0.34, 0.96} {
			mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{sx, winY, ez}, [3]float64{0.09, winH + 0.06, 0.10})
		}
		// Dual round headlights.
		for _, hx := range []float64{-0.68, 0.68} {
			mstrcAddCylinder(b.parts[mstrcMatBrass],
				[3]float64{hx, baseY + floorY + 0.42, end * (totalLen*0.5 - 0.02)},
				[3]float64{hx, baseY + floorY + 0.42, end * (totalLen*0.5 + 0.06)},
				0.13, 0.14, 14, true, true)
			mstrcAddCylinder(b.parts[mstrcMatHeadlight],
				[3]float64{hx, baseY + floorY + 0.42, end * (totalLen*0.5 + 0.04)},
				[3]float64{hx, baseY + floorY + 0.42, end * (totalLen*0.5 + 0.08)},
				0.11, 0.11, 14, true, true)
		}
		// Elevated destination headboard above windshield.
		mstrcAddBox(b.parts[mstrcMatBody], [3]float64{0, baseY + eaveY + 0.12, end * (totalLen*0.5 - 0.30)}, [3]float64{1.22, 0.28, 0.24})
		mstrcAddBox(b.parts[mstrcMatHeadlight], [3]float64{0, baseY + eaveY + 0.12, end * (totalLen*0.5 - 0.17)}, [3]float64{1.04, 0.18, 0.04})
	}

	// Cream header fascia & arched roof.
	mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{0, baseY + eaveY - 0.04, 0}, [3]float64{width + 0.04, 0.16, totalLen - 0.36})
	mstrcAddArchedRoof(b.parts[mstrcMatRoof], 0, baseY+eaveY+0.02, width+0.06, totalLen-0.30, roofTopY-eaveY-0.02, 10)

	// Roof resistor box housing.
	mstrcAddBox(b.parts[mstrcMatBogie], [3]float64{0, baseY + roofTopY + 0.10, -2.0}, [3]float64{1.15, 0.20, 2.20})

	if opts.Pantograph {
		mstrcAddPantographDiamond(b, 1.4, baseY+roofTopY+0.04, 1.45, 1.35)
	}
}

// --- Preset 3: Modern Aerodynamic Low-Floor Articulated Light-Rail Tram ---

func mstrcBuildModern(b *mstrcBuilder, opts mstrcOptions, baseY float64) {
	const (
		totalLen = 16.4
		width    = 2.60
		gauge    = 1.435
		wheelR   = 0.32
		skirtY   = 0.26
		beltY    = 1.24
		eaveY    = 2.86
		roofTopY = 3.16
	)

	if opts.Tracks {
		mstrcAddTracks(b, totalLen+3.6, width+1.4, gauge, baseY, false)
	}

	// Three shrouded low-floor bogie trucks (front, center, rear).
	for _, bz := range []float64{-5.2, 0.0, 5.2} {
		mstrcAddBogieTruck(b, bz, baseY, gauge, wheelR, 1.55)
	}

	// Three articulated car modules: rear (-5.35), center (0.0), front (+5.35).
	type modSpec struct {
		zCenter float64
		length  float64
	}
	mods := []modSpec{
		{zCenter: -5.35, length: 4.9},
		{zCenter: 0.0, length: 4.5},
		{zCenter: 5.35, length: 4.9},
	}

	for _, m := range mods {
		// Low-floor side skirt & body.
		lowerH := beltY - skirtY
		mstrcAddBox(b.parts[mstrcMatBody], [3]float64{0, baseY + skirtY + lowerH*0.5, m.zCenter}, [3]float64{width, lowerH, m.length})
		// Metallic accent stripe along the waist.
		mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{0, baseY + beltY, m.zCenter}, [3]float64{width + 0.03, 0.14, m.length + 0.02})
		// Flush panoramic glass upper body.
		winH := eaveY - beltY - 0.16
		winY := baseY + beltY + 0.08 + winH*0.5
		mstrcAddBox(b.parts[mstrcMatWindow], [3]float64{0, winY, m.zCenter}, [3]float64{width - 0.04, winH, m.length - 0.06})
		// Thin dark mullions + chrome upper roof rail.
		nPanes := 3
		for i := 0; i <= nPanes; i++ {
			z := m.zCenter - m.length*0.5 + float64(i)*(m.length/float64(nPanes))
			for _, side := range []float64{-1, 1} {
				mstrcAddBox(b.parts[mstrcMatBogie], [3]float64{side * (width * 0.5), winY, z}, [3]float64{0.05, winH + 0.04, 0.08})
			}
		}
		// Upper fascia and streamlined roof fairing.
		mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{0, baseY + eaveY, m.zCenter}, [3]float64{width + 0.02, 0.22, m.length})
		mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{0, baseY + roofTopY - 0.04, m.zCenter}, [3]float64{width - 0.28, 0.18, m.length - 0.10})
	}

	// Dark accordion bellows articulation joints between modules.
	for _, jz := range []float64{-2.58, 2.58} {
		for r := -2; r <= 2; r++ {
			rz := jz + float64(r)*0.12
			scaleW := width - 0.18
			if r%2 == 0 {
				scaleW -= 0.06
			}
			mstrcAddBox(b.parts[mstrcMatBogie], [3]float64{0, baseY + (skirtY+eaveY)*0.5 + 0.06, rz}, [3]float64{scaleW, eaveY - skirtY - 0.08, 0.09})
		}
	}

	// Aerodynamic raked nose and tail cabs with flush windshields, LED destination board, and sleek headlight clusters.
	for _, end := range []float64{-1, 1} {
		baseZ := end * 7.80
		// Sloped lower nose bumper.
		mstrcAddOrientedBox(b.parts[mstrcMatBody],
			[3]float64{0, baseY + skirtY + 0.44, baseZ + end*0.36},
			[3]float64{width - 0.18, 0.92, 0.78},
			end*0.18, 0, 0)
		// Raked panoramic windshield.
		mstrcAddOrientedBox(b.parts[mstrcMatWindow],
			[3]float64{0, baseY + beltY + 0.80, baseZ + end*0.26},
			[3]float64{width - 0.22, 1.56, 0.26},
			-end*0.26, 0, 0)
		// Aerodynamic nose roof cap.
		mstrcAddOrientedBox(b.parts[mstrcMatRoof],
			[3]float64{0, baseY + eaveY - 0.02, baseZ + end*0.02},
			[3]float64{width - 0.24, 0.26, 0.62},
			-end*0.18, 0, 0)
		// LED destination matrix display behind upper windshield.
		mstrcAddBox(b.parts[mstrcMatHeadlight], [3]float64{0, baseY + eaveY - 0.24, baseZ + end*0.24}, [3]float64{1.28, 0.18, 0.08})
		// Twin sleek LED headlight bars.
		for _, hx := range []float64{-0.82, 0.82} {
			mstrcAddBox(b.parts[mstrcMatBrass], [3]float64{hx, baseY + skirtY + 0.56, baseZ + end*0.74}, [3]float64{0.44, 0.14, 0.08})
			mstrcAddBox(b.parts[mstrcMatHeadlight], [3]float64{hx, baseY + skirtY + 0.56, baseZ + end*0.78}, [3]float64{0.38, 0.10, 0.04})
		}
	}

	// Streamlined roof HVAC pods & inverter fairings.
	for _, hz := range []float64{-5.2, 5.2} {
		mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{0, baseY + roofTopY + 0.14, hz}, [3]float64{1.65, 0.24, 2.80})
		mstrcAddBox(b.parts[mstrcMatBogie], [3]float64{0, baseY + roofTopY + 0.26, hz}, [3]float64{1.25, 0.05, 2.20})
	}

	if opts.Pantograph {
		mstrcAddPantographZ(b, 0.0, baseY+roofTopY+0.06, 1.45, 1.30)
	}
}

// --- Preset 4: Heritage Double-Decker Urban Tram (Hong Kong / Blackpool) ---

func mstrcBuildDoubleDecker(b *mstrcBuilder, opts mstrcOptions, baseY float64) {
	const (
		totalLen = 9.4
		width    = 2.08 // Distinctively narrow heritage urban tram
		gauge    = 1.067
		wheelR   = 0.34
		floor1Y  = 0.72
		belt1Y   = 1.52
		deck2Y   = 2.48
		belt2Y   = 3.16
		eave2Y   = 4.18
		roofTopY = 4.48
	)

	if opts.Tracks {
		mstrcAddTracks(b, totalLen+3.2, width+1.4, gauge, baseY, false)
	}

	// Compact narrow-gauge twin-axle steel truck.
	mstrcAddBogieTruck(b, 1.85, baseY, gauge, wheelR, 1.40)
	mstrcAddBogieTruck(b, -1.85, baseY, gauge, wheelR, 1.40)

	// Underframe chassis.
	mstrcAddBox(b.parts[mstrcMatBogie], [3]float64{0, baseY + floor1Y - 0.16, 0}, [3]float64{width - 0.16, 0.20, totalLen - 0.4})

	// Lower deck body.
	mstrcAddBox(b.parts[mstrcMatBody], [3]float64{0, baseY + (floor1Y+belt1Y)*0.5, 0}, [3]float64{width, belt1Y - floor1Y, totalLen})
	// Lower deck window row.
	win1H := deck2Y - belt1Y - 0.14
	win1Y := baseY + belt1Y + 0.05 + win1H*0.5
	mstrcAddBox(b.parts[mstrcMatWindow], [3]float64{0, win1Y, 0}, [3]float64{width - 0.08, win1H, totalLen - 0.18})

	// Cream inter-deck belt band & advertising fascia.
	mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{0, baseY + deck2Y, 0}, [3]float64{width + 0.08, 0.22, totalLen + 0.08})

	// Upper deck lower apron panel.
	mstrcAddBox(b.parts[mstrcMatBody], [3]float64{0, baseY + (deck2Y+belt2Y)*0.5 + 0.04, 0}, [3]float64{width + 0.02, belt2Y - deck2Y - 0.06, totalLen + 0.04})

	// Upper deck continuous window row.
	win2H := eave2Y - belt2Y - 0.14
	win2Y := baseY + belt2Y + 0.05 + win2H*0.5
	mstrcAddBox(b.parts[mstrcMatWindow], [3]float64{0, win2Y, 0}, [3]float64{width - 0.06, win2H, totalLen - 0.14})

	// Narrow vertical window pillars on both decks (6 bays).
	const bays = 6
	for i := 0; i <= bays; i++ {
		z := -totalLen*0.5 + 0.14 + float64(i)*((totalLen-0.28)/float64(bays))
		for _, side := range []float64{-1, 1} {
			mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{side * (width*0.5 - 0.02), win1Y, z}, [3]float64{0.08, win1H + 0.06, 0.11})
			mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{side * (width*0.5 - 0.01), win2Y, z}, [3]float64{0.08, win2H + 0.06, 0.10})
		}
	}

	// Front and rear end mullions, destination blinds, brass grab rails, and central headlight.
	for _, end := range []float64{-1, 1} {
		ez := end * (totalLen*0.5 - 0.04)
		for _, sx := range []float64{-0.88, -0.30, 0.30, 0.88} {
			mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{sx, win1Y, ez}, [3]float64{0.08, win1H + 0.06, 0.10})
			mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{sx, win2Y, ez}, [3]float64{0.08, win2H + 0.06, 0.10})
		}
		// Central vintage headlight.
		mstrcAddCylinder(b.parts[mstrcMatBrass],
			[3]float64{0, baseY + floor1Y + 0.44, end * (totalLen*0.5 - 0.02)},
			[3]float64{0, baseY + floor1Y + 0.44, end * (totalLen*0.5 + 0.08)},
			0.16, 0.17, 16, true, true)
		mstrcAddCylinder(b.parts[mstrcMatHeadlight],
			[3]float64{0, baseY + floor1Y + 0.44, end * (totalLen*0.5 + 0.06)},
			[3]float64{0, baseY + floor1Y + 0.44, end * (totalLen*0.5 + 0.10)},
			0.13, 0.13, 16, true, true)
		// Upper-deck destination blind box.
		mstrcAddBox(b.parts[mstrcMatBody], [3]float64{0, baseY + eave2Y - 0.02, end * (totalLen*0.5 + 0.02)}, [3]float64{1.14, 0.24, 0.12})
		mstrcAddBox(b.parts[mstrcMatHeadlight], [3]float64{0, baseY + eave2Y - 0.02, end * (totalLen*0.5 + 0.09)}, [3]float64{0.96, 0.15, 0.03})
		// Bumper bar.
		mstrcAddBox(b.parts[mstrcMatBogie], [3]float64{0, baseY + floor1Y - 0.04, end * (totalLen*0.5 + 0.08)}, [3]float64{width - 0.24, 0.12, 0.14})
	}

	// Upper roof fascia and arched roof with rain gutters.
	mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{0, baseY + eave2Y, 0}, [3]float64{width + 0.12, 0.14, totalLen + 0.14})
	mstrcAddArchedRoof(b.parts[mstrcMatRoof], 0, baseY+eave2Y+0.04, width+0.14, totalLen+0.18, roofTopY-eave2Y-0.04, 10)

	if opts.Pantograph {
		mstrcAddTrolleyPole(b, 0, baseY+roofTopY+0.02, 2.55, 1.05)
	}
}

// --- Preset 5: Futuristic Autonomous Mag-Lev Cyber Transit Pod ---

func mstrcBuildCyber(b *mstrcBuilder, opts mstrcOptions, baseY float64) {
	const (
		totalLen = 13.0
		width    = 2.74
		gauge    = 1.60
		hoverY   = 0.36
		beltY    = 1.38
		eaveY    = 2.68
		roofTopY = 3.04
	)

	if opts.Tracks {
		mstrcAddTracks(b, totalLen+3.6, width+1.6, gauge, baseY, false)
	}

	// Grounded mag-lev guide shoes / coil pods underneath the chassis.
	for _, bz := range []float64{-4.0, 0.0, 4.0} {
		for _, side := range []float64{-1, 1} {
			px := side * (gauge * 0.5)
			mstrcAddBox(b.parts[mstrcMatBogie], [3]float64{px, baseY + 0.18, bz}, [3]float64{0.34, 0.36, 1.90})
			mstrcAddBox(b.parts[mstrcMatHeadlight], [3]float64{px + side*0.16, baseY + 0.22, bz}, [3]float64{0.05, 0.08, 1.60})
		}
		mstrcAddBox(b.parts[mstrcMatBogie], [3]float64{0, baseY + 0.28, bz}, [3]float64{gauge, 0.16, 1.20})
	}

	// Faceted lower fuselage hull with beveled side skirts.
	mstrcAddBox(b.parts[mstrcMatBody], [3]float64{0, baseY + (hoverY+beltY)*0.5, 0}, [3]float64{width, beltY - hoverY, totalLen - 2.2})
	for _, side := range []float64{-1, 1} {
		mstrcAddOrientedBox(b.parts[mstrcMatBody],
			[3]float64{side * (width*0.5 - 0.10), baseY + hoverY + 0.14, 0},
			[3]float64{0.24, 0.34, totalLen - 2.0},
			0, 0, side*0.38)
		// Continuous glowing neon waist trim strip.
		mstrcAddBox(b.parts[mstrcMatHeadlight], [3]float64{side * (width*0.5 + 0.02), baseY + beltY - 0.04, 0}, [3]float64{0.05, 0.07, totalLen - 2.0})
		// Secondary lower cyan/accent trim.
		mstrcAddBox(b.parts[mstrcMatBrass], [3]float64{side * (width*0.5 + 0.01), baseY + hoverY + 0.28, 0}, [3]float64{0.05, 0.06, totalLen - 2.4})
	}

	// Seamless wrap-around glass canopy with angled exo-frame ribs.
	winH := eaveY - beltY - 0.10
	winY := baseY + beltY + 0.05 + winH*0.5
	mstrcAddBox(b.parts[mstrcMatWindow], [3]float64{0, winY, 0}, [3]float64{width - 0.14, winH, totalLen - 2.0})
	for _, rz := range []float64{-4.2, -1.6, 1.6, 4.2} {
		for _, side := range []float64{-1, 1} {
			mstrcAddOrientedBox(b.parts[mstrcMatRoof],
				[3]float64{side * (width*0.5 - 0.04), winY, rz},
				[3]float64{0.10, winH + 0.14, 0.18},
				0.22, 0, 0)
		}
	}

	// Angular chamfered roof spine + LiDAR sensor domes.
	mstrcAddBox(b.parts[mstrcMatRoof], [3]float64{0, baseY + eaveY + 0.06, 0}, [3]float64{width - 0.36, 0.22, totalLen - 2.2})
	mstrcAddBox(b.parts[mstrcMatBody], [3]float64{0, baseY + roofTopY - 0.06, 0}, [3]float64{width - 0.96, 0.18, totalLen - 3.0})
	for _, end := range []float64{-1, 1} {
		// Autonomous LiDAR sensor pod on roof.
		mstrcAddCylinder(b.parts[mstrcMatBogie],
			[3]float64{0, baseY + roofTopY + 0.02, end * 4.4},
			[3]float64{0, baseY + roofTopY + 0.18, end * 4.4},
			0.18, 0.14, 14, true, true)
		mstrcAddCylinder(b.parts[mstrcMatHeadlight],
			[3]float64{0, baseY + roofTopY + 0.10, end * 4.4},
			[3]float64{0, baseY + roofTopY + 0.15, end * 4.4},
			0.185, 0.185, 14, false, false)

		// Faceted angular nose & tail wedges.
		nz := end * (totalLen*0.5 - 0.62)
		mstrcAddOrientedBox(b.parts[mstrcMatBody],
			[3]float64{0, baseY + hoverY + 0.48, nz},
			[3]float64{width - 0.26, 0.96, 1.24},
			end*0.24, 0, 0)
		mstrcAddOrientedBox(b.parts[mstrcMatWindow],
			[3]float64{0, baseY + beltY + 0.66, nz - end*0.18},
			[3]float64{width - 0.32, 1.32, 0.36},
			-end*0.42, 0, 0)
		// Glowing neon nose chevron bar.
		mstrcAddBox(b.parts[mstrcMatHeadlight], [3]float64{0, baseY + hoverY + 0.54, end * (totalLen*0.5 + 0.02)}, [3]float64{width - 0.62, 0.11, 0.08})
		mstrcAddBox(b.parts[mstrcMatHeadlight], [3]float64{0, baseY + eaveY - 0.18, nz - end*0.12}, [3]float64{1.40, 0.12, 0.08})
	}

	if opts.Pantograph {
		mstrcAddPantographZ(b, 0.0, baseY+roofTopY+0.04, 1.35, 1.15)
	}
}

// --- Preset 6: Wrecked Abandoned Post-Apocalyptic Streetcar ---

func mstrcBuildWrecked(b *mstrcBuilder, opts mstrcOptions, baseY float64) {
	const (
		totalLen = 10.2
		width    = 2.38
		gauge    = 1.435
		wheelR   = 0.34
		floorY   = 0.72
		beltY    = 1.54
		eaveY    = 2.66
		roofTopY = 3.00
	)

	// Build tracks first (un-tilted, with broken/heaved sleepers & split rails).
	if opts.Tracks {
		mstrcAddTracks(b, totalLen+3.4, width+1.5, gauge, baseY, true)
	}

	// Build the streetcar body into a temporary builder so we can tilt/derail the whole hull cleanly.
	car := mstrcNewBuilder(opts.Seed + 99)

	// One intact bogie at rear, one collapsed/skewed bogie at front.
	mstrcAddBogieTruck(car, -2.8, baseY, gauge, wheelR, 1.55)
	mstrcAddBogieTruck(car, 2.7, baseY-0.14, gauge, wheelR*0.92, 1.55)

	// Underframe & buckled lower hull.
	mstrcAddBox(car.parts[mstrcMatBogie], [3]float64{0, baseY + floorY - 0.16, 0}, [3]float64{width - 0.16, 0.20, totalLen - 0.5})
	lowerH := beltY - floorY
	mstrcAddBox(car.parts[mstrcMatBody], [3]float64{0, baseY + floorY + lowerH*0.5, 0}, [3]float64{width, lowerH, totalLen - 0.4})

	// Buckled/dented side panels.
	for _, pz := range []float64{-3.2, 0.4, 3.1} {
		side := 1.0
		if pz < 0 {
			side = -1.0
		}
		mstrcAddOrientedBox(car.parts[mstrcMatBody],
			[3]float64{side * (width*0.5 + 0.03), baseY + floorY + lowerH*0.52, pz},
			[3]float64{0.08, lowerH * 0.85, 1.6},
			car.rng.signed(0.06), car.rng.signed(0.05), car.rng.signed(0.10))
	}

	// Window mullions with several missing/shattered window panes.
	winH := eaveY - beltY - 0.16
	winY := baseY + beltY + 0.06 + winH*0.5
	const bays = 6
	usableLen := totalLen - 1.0
	bayLen := usableLen / float64(bays)
	for i := 0; i <= bays; i++ {
		z := -usableLen*0.5 + float64(i)*bayLen
		for _, side := range []float64{-1, 1} {
			mstrcAddOrientedBox(car.parts[mstrcMatRoof],
				[3]float64{side * (width*0.5 - 0.03), winY, z},
				[3]float64{0.09, winH + 0.06, 0.13},
				car.rng.signed(0.04), 0, car.rng.signed(0.05))
		}
		// Only place glass in about half the bays (rest are shattered/empty).
		if i < bays {
			bayMid := z + bayLen*0.5
			for _, side := range []float64{-1, 1} {
				if car.rng.float64() > 0.45 {
					mstrcAddBox(car.parts[mstrcMatWindow],
						[3]float64{side * (width*0.5 - 0.05), winY, bayMid},
						[3]float64{0.04, winH * 0.88, bayLen - 0.16})
				}
			}
		}
	}

	// Front & rear ends with crooked bumper and battered headlight.
	for _, end := range []float64{-1, 1} {
		mstrcAddOrientedBox(car.parts[mstrcMatBogie],
			[3]float64{0, baseY + floorY - 0.04, end * (totalLen*0.5 - 0.12)},
			[3]float64{width - 0.34, 0.14, 0.16},
			0, car.rng.signed(0.08), car.rng.signed(0.10))
		mstrcAddCylinder(car.parts[mstrcMatBrass],
			[3]float64{0, baseY + floorY + 0.44, end * (totalLen*0.5 - 0.24)},
			[3]float64{0, baseY + floorY + 0.44, end * (totalLen*0.5 - 0.12)},
			0.15, 0.16, 14, true, true)
		if end > 0 {
			mstrcAddCylinder(car.parts[mstrcMatHeadlight],
				[3]float64{0, baseY + floorY + 0.44, end * (totalLen*0.5 - 0.14)},
				[3]float64{0, baseY + floorY + 0.44, end * (totalLen*0.5 - 0.10)},
				0.12, 0.12, 14, true, true)
		}
	}

	// Sagging/dented roof in two slightly misaligned halves.
	mstrcAddArchedRoof(car.parts[mstrcMatRoof], -totalLen*0.24, baseY+eaveY, width+0.08, totalLen*0.52, roofTopY-eaveY, 8)
	mstrcAddOrientedBox(car.parts[mstrcMatRoof],
		[3]float64{0.04, baseY + eaveY + 0.10, totalLen * 0.22},
		[3]float64{width + 0.06, 0.26, totalLen * 0.50},
		-0.05, 0.02, -0.06)

	// Bent/collapsed pantograph if enabled.
	if opts.Pantograph {
		mstrcAddOrientedBox(car.parts[mstrcMatPantograph],
			[3]float64{0.18, baseY + roofTopY + 0.38, 0.4},
			[3]float64{1.10, 0.07, 1.35},
			0.18, 0.22, -0.34)
		mstrcAddCylinder(car.parts[mstrcMatPantograph],
			[3]float64{-0.35, baseY + roofTopY, 0.1},
			[3]float64{0.42, baseY + roofTopY + 0.72, 0.85},
			0.032, 0.032, 8, true, true)
		mstrcAddCylinder(car.parts[mstrcMatPantograph],
			[3]float64{0.35, baseY + roofTopY, 0.1},
			[3]float64{0.62, baseY + roofTopY + 0.56, 0.65},
			0.032, 0.032, 8, true, true)
	}

	// Apply deterministic derailment tilt (roll + slight pitch/yaw) to the carbody and merge into b.
	roll := 0.11 + b.rng.signed(0.03)
	pitch := -0.035 + b.rng.signed(0.015)
	yaw := b.rng.signed(0.04)
	mstrcMergeTransformed(b, car, [3]float64{0, baseY + 0.6, 0}, pitch, yaw, roll)
}

// --- Shared Mechanical Assemblies ---

func mstrcAddBogieTruck(b *mstrcBuilder, zCenter, baseY, gauge, wheelR, wheelbase float64) {
	sm := b.parts[mstrcMatBogie]
	axleY := baseY + wheelR
	halfG := gauge * 0.5
	halfWB := wheelbase * 0.5

	// Two axles with flanged steel wheels.
	for _, dz := range []float64{-halfWB, halfWB} {
		az := zCenter + dz
		// Solid steel axle shaft.
		mstrcAddCylinder(sm,
			[3]float64{-halfG - 0.12, axleY, az},
			[3]float64{halfG + 0.12, axleY, az},
			0.065, 0.065, 10, true, true)
		// Left & right flanged railway wheels.
		mstrcAddFlangedWheel(sm, [3]float64{-halfG, axleY, az}, wheelR, 0.12, 1.0, mstrcWheelSegs)
		mstrcAddFlangedWheel(sm, [3]float64{halfG, axleY, az}, wheelR, 0.12, -1.0, mstrcWheelSegs)
	}

	// Sideframes and central spring bolster.
	for _, side := range []float64{-1, 1} {
		fx := side * (halfG + 0.14)
		mstrcAddBox(sm, [3]float64{fx, axleY + 0.04, zCenter}, [3]float64{0.10, 0.20, wheelbase + 0.55})
		// Coil spring blocks.
		mstrcAddCylinder(sm,
			[3]float64{fx, axleY + 0.08, zCenter},
			[3]float64{fx, axleY + 0.30, zCenter},
			0.09, 0.09, 10, true, true)
	}
	mstrcAddBox(sm, [3]float64{0, axleY + 0.22, zCenter}, [3]float64{gauge + 0.34, 0.16, 0.42})
}

func mstrcAddFlangedWheel(sm *mstrcSubmesh, center [3]float64, radius, width, flangeSide float64, segs int) {
	halfW := width * 0.5
	// Main wheel tread cylinder.
	mstrcAddCylinder(sm,
		[3]float64{center[0] - halfW, center[1], center[2]},
		[3]float64{center[0] + halfW, center[1], center[2]},
		radius, radius, segs, true, true)
	// Inner steel flange ring.
	flangeX := center[0] + flangeSide*(halfW-0.015)
	mstrcAddCylinder(sm,
		[3]float64{flangeX - 0.018, center[1], center[2]},
		[3]float64{flangeX + 0.018, center[1], center[2]},
		radius+0.038, radius+0.038, segs, true, true)
	// Outer axlebox hub cap.
	hubX := center[0] - flangeSide*(halfW+0.04)
	mstrcAddCylinder(sm,
		[3]float64{center[0] - flangeSide*halfW, center[1], center[2]},
		[3]float64{hubX, center[1], center[2]},
		radius*0.36, radius*0.30, 10, true, true)
}

func mstrcAddCowcatcher(b *mstrcBuilder, endDir, endZ, lowY, width float64) {
	sm := b.parts[mstrcMatBogie]
	baseZ := endZ - endDir*0.08
	tipZ := endZ + endDir*0.54
	topY := lowY + 0.38
	// Horizontal top & bottom crossbars.
	mstrcAddBox(sm, [3]float64{0, topY, baseZ}, [3]float64{width, 0.05, 0.05})
	mstrcAddBox(sm, [3]float64{0, lowY, tipZ}, [3]float64{width * 0.88, 0.05, 0.06})
	// Slatted steel guard bars.
	const slats = 7
	for i := 0; i < slats; i++ {
		t := float64(i)/float64(slats-1) - 0.5
		x0 := t * width
		x1 := t * (width * 0.86)
		mstrcAddCylinder(sm,
			[3]float64{x0, topY, baseZ},
			[3]float64{x1, lowY, tipZ},
			0.020, 0.020, 6, true, true)
	}
}

func mstrcAddPantographDiamond(b *mstrcBuilder, zCenter, baseY, spanZ, height float64) {
	sm := b.parts[mstrcMatPantograph]
	// Base frame & ceramic insulators.
	mstrcAddBox(sm, [3]float64{0, baseY + 0.04, zCenter}, [3]float64{0.96, 0.06, 0.86})
	for _, sx := range []float64{-0.42, 0.42} {
		for _, sz := range []float64{-0.36, 0.36} {
			mstrcAddCylinder(b.parts[mstrcMatRoof],
				[3]float64{sx, baseY - 0.04, zCenter + sz},
				[3]float64{sx, baseY + 0.06, zCenter + sz},
				0.045, 0.045, 8, true, true)
		}
	}

	kneeY := baseY + height*0.52
	topY := baseY + height
	halfSpan := spanZ * 0.5
	for _, sx := range []float64{-0.38, 0.38} {
		// Lower arms from base out to front/rear knees.
		mstrcAddCylinder(sm, [3]float64{sx, baseY + 0.06, zCenter - 0.22}, [3]float64{sx, kneeY, zCenter - halfSpan}, 0.024, 0.024, 8, true, true)
		mstrcAddCylinder(sm, [3]float64{sx, baseY + 0.06, zCenter + 0.22}, [3]float64{sx, kneeY, zCenter + halfSpan}, 0.024, 0.024, 8, true, true)
		// Upper arms from knees back to center collector head.
		mstrcAddCylinder(sm, [3]float64{sx, kneeY, zCenter - halfSpan}, [3]float64{sx, topY, zCenter - 0.08}, 0.020, 0.020, 8, true, true)
		mstrcAddCylinder(sm, [3]float64{sx, kneeY, zCenter + halfSpan}, [3]float64{sx, topY, zCenter + 0.08}, 0.020, 0.020, 8, true, true)
	}
	// Crossbars at knees and overhead contact bow shoe.
	mstrcAddCylinder(sm, [3]float64{-0.40, kneeY, zCenter - halfSpan}, [3]float64{0.40, kneeY, zCenter - halfSpan}, 0.022, 0.022, 8, true, true)
	mstrcAddCylinder(sm, [3]float64{-0.40, kneeY, zCenter + halfSpan}, [3]float64{0.40, kneeY, zCenter + halfSpan}, 0.022, 0.022, 8, true, true)
	mstrcAddBox(sm, [3]float64{0, topY + 0.04, zCenter}, [3]float64{1.48, 0.045, 0.16})
	// Curved horn tips on collector shoe.
	for _, side := range []float64{-1, 1} {
		mstrcAddOrientedBox(sm, [3]float64{side * 0.84, topY - 0.02, zCenter}, [3]float64{0.24, 0.035, 0.12}, 0, 0, -side*0.45)
	}
}

func mstrcAddPantographZ(b *mstrcBuilder, zCenter, baseY, reachZ, height float64) {
	sm := b.parts[mstrcMatPantograph]
	mstrcAddBox(sm, [3]float64{0, baseY + 0.04, zCenter}, [3]float64{0.92, 0.06, 0.72})
	kneeY := baseY + height*0.50
	kneeZ := zCenter - reachZ*0.62
	topY := baseY + height
	topZ := zCenter + reachZ*0.24

	// Single heavy lower arm + twin upper arms forming a sleek Z-profile.
	mstrcAddCylinder(sm, [3]float64{0, baseY + 0.06, zCenter + 0.18}, [3]float64{0, kneeY, kneeZ}, 0.038, 0.034, 8, true, true)
	for _, sx := range []float64{-0.26, 0.26} {
		mstrcAddCylinder(sm, [3]float64{sx * 0.4, kneeY, kneeZ}, [3]float64{sx, topY, topZ}, 0.022, 0.022, 8, true, true)
	}
	mstrcAddBox(sm, [3]float64{0, topY + 0.04, topZ}, [3]float64{1.56, 0.045, 0.18})
	for _, side := range []float64{-1, 1} {
		mstrcAddOrientedBox(sm, [3]float64{side * 0.88, topY - 0.02, topZ}, [3]float64{0.24, 0.035, 0.12}, 0, 0, -side*0.42)
	}
}

func mstrcAddTrolleyPole(b *mstrcBuilder, zCenter, baseY, poleLen, riseY float64) {
	sm := b.parts[mstrcMatPantograph]
	// Swivel turret base on roof.
	mstrcAddCylinder(sm, [3]float64{0, baseY, zCenter}, [3]float64{0, baseY + 0.16, zCenter}, 0.24, 0.18, 12, true, true)
	// Angled heritage trolley pole extending backward and upward.
	tipZ := zCenter - poleLen
	tipY := baseY + 0.14 + riseY
	mstrcAddCylinder(sm, [3]float64{0, baseY + 0.14, zCenter}, [3]float64{0, tipY, tipZ}, 0.032, 0.020, 10, true, true)
	// Brass trolley wheel harp at tip.
	mstrcAddCylinder(b.parts[mstrcMatBrass],
		[3]float64{-0.06, tipY + 0.04, tipZ},
		[3]float64{0.06, tipY + 0.04, tipZ},
		0.08, 0.08, 12, true, true)
}

func mstrcAddTracks(b *mstrcBuilder, length, bedWidth, gauge, railTopY float64, broken bool) {
	bedH := railTopY - 0.02
	if bedH < 0.08 {
		bedH = 0.08
	}
	// Main cobblestone / asphalt street roadbed slab resting on Y = 0.
	mstrcAddBox(b.parts[mstrcMatTracks], [3]float64{0, bedH * 0.5, 0}, [3]float64{bedWidth, bedH, length})

	// Subtle cobblestone / sleeper paving blocks along the gauge channel.
	step := 0.65
	nBlocks := int(length / step)
	for i := 0; i < nBlocks; i++ {
		bz := -length*0.5 + (float64(i)+0.5)*step
		hBump := 0.012 + b.rng.float64()*0.008
		if broken {
			mstrcAddOrientedBox(b.parts[mstrcMatTracks],
				[3]float64{b.rng.signed(0.08), bedH + hBump*0.5, bz},
				[3]float64{gauge + 0.55, hBump + 0.03, 0.26},
				b.rng.signed(0.06), b.rng.signed(0.08), b.rng.signed(0.08))
		} else {
			mstrcAddBox(b.parts[mstrcMatTracks],
				[3]float64{0, bedH + hBump*0.5, bz},
				[3]float64{gauge - 0.16, hBump, 0.44})
		}
	}

	// Embedded twin steel grooved tram rails with top surface at railTopY.
	halfG := gauge * 0.5
	railH := 0.055
	railY := railTopY - railH*0.5
	for _, side := range []float64{-1, 1} {
		rx := side * halfG
		if !broken {
			mstrcAddBox(b.parts[mstrcMatRails], [3]float64{rx, railY, 0}, [3]float64{0.075, railH, length})
			// Inner lip of grooved streetcar rail.
			mstrcAddBox(b.parts[mstrcMatRails], [3]float64{rx - side*0.065, railY - 0.008, 0}, [3]float64{0.035, railH * 0.75, length})
		} else {
			// Two slightly misaligned / gapped broken rail segments.
			segLen := length*0.44 - 0.15
			mstrcAddOrientedBox(b.parts[mstrcMatRails],
				[3]float64{rx, railY, -length * 0.26},
				[3]float64{0.075, railH, segLen},
				0, b.rng.signed(0.03), 0)
			mstrcAddOrientedBox(b.parts[mstrcMatRails],
				[3]float64{rx + side*0.05, railY + 0.02, length * 0.26},
				[3]float64{0.075, railH, segLen},
				0.025, b.rng.signed(0.05), 0)
		}
	}
}

// --- Geometry Primitives ---

func mstrcAddArchedRoof(sm *mstrcSubmesh, zCenter, baseY, width, length, archH float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	z0 := zCenter - length*0.5
	z1 := zCenter + length*0.5
	halfW := width * 0.5

	// Build arched profile points across X (from -halfW to +halfW).
	ptsX := make([]float64, segs+1)
	ptsY := make([]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs) // 0..1
		u := t*2.0 - 1.0                // -1..1
		ptsX[i] = u * halfW
		ptsY[i] = baseY + archH*math.Cos(u*math.Pi*0.5)
	}

	// Curved top shell.
	for i := 0; i < segs; i++ {
		p00 := [3]float64{ptsX[i], ptsY[i], z0}
		p10 := [3]float64{ptsX[i+1], ptsY[i+1], z0}
		p11 := [3]float64{ptsX[i+1], ptsY[i+1], z1}
		p01 := [3]float64{ptsX[i], ptsY[i], z1}
		mstrcAddQuad(sm, p00, p01, p11, p10)
	}
	// Flat underside closing the roof volume.
	mstrcAddQuad(sm,
		[3]float64{-halfW, baseY, z0},
		[3]float64{halfW, baseY, z0},
		[3]float64{halfW, baseY, z1},
		[3]float64{-halfW, baseY, z1})

	// Front and rear arched end caps.
	for i := 0; i < segs; i++ {
		// Rear cap (-Z, normal -Z)
		mstrcAddTri(sm,
			[3]float64{0, baseY, z0},
			[3]float64{ptsX[i], ptsY[i], z0},
			[3]float64{ptsX[i+1], ptsY[i+1], z0})
		// Front cap (+Z, normal +Z)
		mstrcAddTri(sm,
			[3]float64{0, baseY, z1},
			[3]float64{ptsX[i+1], ptsY[i+1], z1},
			[3]float64{ptsX[i], ptsY[i], z1})
	}
}

func mstrcAddBox(sm *mstrcSubmesh, center, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	cx, cy, cz := center[0], center[1], center[2]
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +X
	mstrcAddQuad(sm, [3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1})
	// -X
	mstrcAddQuad(sm, [3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0})
	// +Y
	mstrcAddQuad(sm, [3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0})
	// -Y
	mstrcAddQuad(sm, [3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1})
	// +Z
	mstrcAddQuad(sm, [3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1})
	// -Z
	mstrcAddQuad(sm, [3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0})
}

func mstrcAddOrientedBox(sm *mstrcSubmesh, center, size [3]float64, rotX, rotY, rotZ float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		p := mstrcRotateXYZ([3]float64{lx, ly, lz}, rotX, rotY, rotZ)
		return [3]float64{center[0] + p[0], center[1] + p[1], center[2] + p[2]}
	}
	v000 := xf(-hx, -hy, -hz)
	v100 := xf(hx, -hy, -hz)
	v110 := xf(hx, hy, -hz)
	v010 := xf(-hx, hy, -hz)
	v001 := xf(-hx, -hy, hz)
	v101 := xf(hx, -hy, hz)
	v111 := xf(hx, hy, hz)
	v011 := xf(-hx, hy, hz)

	mstrcAddQuad(sm, v101, v100, v110, v111) // +X
	mstrcAddQuad(sm, v000, v001, v011, v010) // -X
	mstrcAddQuad(sm, v011, v111, v110, v010) // +Y
	mstrcAddQuad(sm, v000, v100, v101, v001) // -Y
	mstrcAddQuad(sm, v001, v101, v111, v011) // +Z
	mstrcAddQuad(sm, v100, v000, v010, v110) // -Z
}

func mstrcAddCylinder(sm *mstrcSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-8 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mstrcNormalize(mstrcCross(ref, dir))
	vAxis := mstrcNormalize(mstrcCross(dir, uAxis))

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := uAxis[0]*ca + vAxis[0]*sa
		ry := uAxis[1]*ca + vAxis[1]*sa
		rz := uAxis[2]*ca + vAxis[2]*sa
		ring0[i] = [3]float64{p0[0] + rx*r0, p0[1] + ry*r0, p0[2] + rz*r0}
		ring1[i] = [3]float64{p1[0] + rx*r1, p1[1] + ry*r1, p1[2] + rz*r1}
	}

	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		mstrcAddQuad(sm, ring0[i], ring0[ni], ring1[ni], ring1[i])
		if cap0 {
			mstrcAddTri(sm, p0, ring0[ni], ring0[i])
		}
		if cap1 {
			mstrcAddTri(sm, p1, ring1[i], ring1[ni])
		}
	}
}

func mstrcAddQuad(sm *mstrcSubmesh, a, b, c, d [3]float64) {
	ab := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	ad := [3]float64{d[0] - a[0], d[1] - a[1], d[2] - a[2]}
	n := mstrcNormalize(mstrcCross(ab, ad))
	uLen := math.Sqrt(ab[0]*ab[0] + ab[1]*ab[1] + ab[2]*ab[2])
	vLen := math.Sqrt(ad[0]*ad[0] + ad[1]*ad[1] + ad[2]*ad[2])
	if uLen < 1e-6 {
		uLen = 1
	}
	if vLen < 1e-6 {
		vLen = 1
	}

	base := uint32(len(sm.positions))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
		math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])},
	)
	sm.normals = append(sm.normals, nv, nv, nv, nv)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen), Y: float32(vLen)},
		math3d.Vec2{X: 0, Y: float32(vLen)},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mstrcAddTri(sm *mstrcSubmesh, a, b, c [3]float64) {
	ab := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	ac := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	n := mstrcNormalize(mstrcCross(ab, ac))
	base := uint32(len(sm.positions))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	sm.normals = append(sm.normals, nv, nv, nv)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func mstrcMergeTransformed(dst, src *mstrcBuilder, pivot [3]float64, rotX, rotY, rotZ float64) {
	for i := mstrcMatKind(0); i < mstrcMatCount; i++ {
		s := src.parts[i]
		d := dst.parts[i]
		if len(s.positions) == 0 {
			continue
		}
		base := uint32(len(d.positions))
		for j := range s.positions {
			p := s.positions[j]
			rel := [3]float64{float64(p.X) - pivot[0], float64(p.Y) - pivot[1], float64(p.Z) - pivot[2]}
			rp := mstrcRotateXYZ(rel, rotX, rotY, rotZ)
			d.positions = append(d.positions, math3d.Vec3{
				X: float32(pivot[0] + rp[0]),
				Y: float32(pivot[1] + rp[1]),
				Z: float32(pivot[2] + rp[2]),
			})

			n := s.normals[j]
			rn := mstrcNormalize(mstrcRotateXYZ([3]float64{float64(n.X), float64(n.Y), float64(n.Z)}, rotX, rotY, rotZ))
			d.normals = append(d.normals, math3d.Vec3{X: float32(rn[0]), Y: float32(rn[1]), Z: float32(rn[2])})
			d.uvs = append(d.uvs, s.uvs[j])
		}
		for _, idx := range s.indices {
			d.indices = append(d.indices, base+idx)
		}
	}
}

func mstrcRotateXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := v[0], v[1], v[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func mstrcCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mstrcNormalize(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mstrcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}
