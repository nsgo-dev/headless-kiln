package meshgo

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
	mgngDefaultPreset  = "temple"
	mgngDefaultFinish  = "bronze"
	mgngDefaultScale   = 1.0
	mgngDefaultMallet  = true
	mgngDefaultBoss    = true
	mgngDefaultTassels = true
	mgngDefaultSeed    = int64(1)
)

var MeshgongCommand = &clikit.Command{
	Name:    "meshgong",
	Summary: "Generate procedural East-Asian temple, dojo, symphonic, gamelan, tabletop, and war gong GLBs",
	Define:  mgngDefine,
}

type mgngOptions struct {
	Preset  string
	Scale   float64
	Mallet  bool
	Boss    bool
	Tassels bool
	Finish  string
	Seed    int64
}

type mgngReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Mallet    bool       `json:"mallet"`
	Boss      bool       `json:"boss"`
	Tassels   bool       `json:"tassels"`
	Seed      int64      `json:"seed"`
	GongCount int        `json:"gongCount"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgngResult struct {
	clikit.Result
	mgngReport
}

func mgngDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		mallet  bool
		boss    bool
		tassels bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mgngDefaultPreset, "gong `style`: temple, dojo, symphonic, gamelan, tabletop, or war")
	fs.Float64Var(&scale, "scale", mgngDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&mallet, "mallet", mgngDefaultMallet, "include padded felt and wood striking mallet")
	fs.BoolVar(&boss, "boss", mgngDefaultBoss, "raise a hammered central dome boss (false for flat tam-tam face)")
	fs.BoolVar(&tassels, "tassels", mgngDefaultTassels, "include hanging crimson silk frame tassels")
	fs.StringVar(&finish, "finish", mgngDefaultFinish, "gong metal `finish`: bronze, gold, aged, lacquer, or iron")
	fs.Int64Var(&seed, "seed", mgngDefaultSeed, "deterministic PRNG `seed` for hammered surface and cord variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gong takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gong needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "temple", "dojo", "symphonic", "gamelan", "tabletop", "war":
		default:
			return clikit.Usagef("-style must be temple, dojo, symphonic, gamelan, tabletop, or war, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "bronze", "gold", "aged", "lacquer", "iron":
		default:
			return clikit.Usagef("-finish must be bronze, gold, aged, lacquer, or iron, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		opts := mgngOptions{
			Preset:  preset,
			Scale:   scale,
			Mallet:  mallet,
			Boss:    boss,
			Tassels: tassels,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := mgngWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgngResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshgong"},
			mgngReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, gongs=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.GongCount, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mgngRNG struct {
	state uint64
}

func mgngNewRNG(seed int64) *mgngRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgngRNG{state: s}
}

func (r *mgngRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgngRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mgngRNG) signed() float64 {
	return r.float64()*2.0 - 1.0
}

type mgngSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgngBuckets struct {
	disc         *mgngSubmesh
	frame        *mgngSubmesh
	cord         *mgngSubmesh
	finial       *mgngSubmesh
	malletHandle *mgngSubmesh
	malletFelt   *mgngSubmesh
}

func mgngNewBuckets() *mgngBuckets {
	return &mgngBuckets{
		disc:         &mgngSubmesh{},
		frame:        &mgngSubmesh{},
		cord:         &mgngSubmesh{},
		finial:       &mgngSubmesh{},
		malletHandle: &mgngSubmesh{},
		malletFelt:   &mgngSubmesh{},
	}
}

func (b *mgngBuckets) all() []*mgngSubmesh {
	return []*mgngSubmesh{
		b.disc,
		b.frame,
		b.cord,
		b.finial,
		b.malletHandle,
		b.malletFelt,
	}
}

type mgngMaterialSpec struct {
	name      string
	sub       *mgngSubmesh
	hex       string
	roughness float32
	metallic  float32
}

type mgngPalette struct {
	discHex         string
	discRough       float32
	discMetal       float32
	frameHex        string
	frameRough      float32
	frameMetal      float32
	cordHex         string
	cordRough       float32
	finialHex       string
	finialRough     float32
	finialMetal     float32
	malletWoodHex   string
	malletWoodRough float32
	malletFeltHex   string
	malletFeltRough float32
}

func mgngPaletteFor(preset, finish string) mgngPalette {
	p := mgngPalette{
		discHex:         "#c68d3e",
		discRough:       0.28,
		discMetal:       0.88,
		frameHex:        "#7a1c19",
		frameRough:      0.26,
		frameMetal:      0.08,
		cordHex:         "#a81d22",
		cordRough:       0.78,
		finialHex:       "#dfb246",
		finialRough:     0.24,
		finialMetal:     0.90,
		malletWoodHex:   "#6b3e22",
		malletWoodRough: 0.48,
		malletFeltHex:   "#e9dec7",
		malletFeltRough: 0.88,
	}

	switch preset {
	case "temple":
		p.frameHex = "#7a1c19"
		p.frameRough = 0.26
		p.frameMetal = 0.08
		p.cordHex = "#b01e24"
		p.finialHex = "#e2b64a"
	case "dojo":
		p.frameHex = "#3d281a"
		p.frameRough = 0.68
		p.frameMetal = 0.02
		p.cordHex = "#8f7553"
		p.finialHex = "#6c5a3e"
		p.finialRough = 0.44
		p.finialMetal = 0.72
		p.malletWoodHex = "#54331c"
		p.malletFeltHex = "#d8ccb4"
	case "symphonic":
		p.frameHex = "#23272c"
		p.frameRough = 0.36
		p.frameMetal = 0.78
		p.cordHex = "#2c3138"
		p.finialHex = "#adb6c0"
		p.finialRough = 0.28
		p.finialMetal = 0.88
		p.malletWoodHex = "#2d241e"
		p.malletFeltHex = "#f0eadc"
	case "gamelan":
		p.frameHex = "#6a3f22"
		p.frameRough = 0.54
		p.frameMetal = 0.04
		p.cordHex = "#a62226"
		p.finialHex = "#dda93c"
		p.malletWoodHex = "#744424"
		p.malletFeltHex = "#e5d5b5"
	case "tabletop":
		p.frameHex = "#4f1f1c"
		p.frameRough = 0.30
		p.frameMetal = 0.06
		p.cordHex = "#b52428"
		p.finialHex = "#e0b34c"
		p.malletWoodHex = "#592620"
		p.malletFeltHex = "#efe5d1"
	case "war":
		p.frameHex = "#49392a"
		p.frameRough = 0.82
		p.frameMetal = 0.02
		p.cordHex = "#7c6548"
		p.finialHex = "#4d5258"
		p.finialRough = 0.50
		p.finialMetal = 0.82
		p.malletWoodHex = "#4e3422"
		p.malletFeltHex = "#b89c78"
	}

	switch finish {
	case "bronze":
		p.discHex = "#c68d3e"
		p.discRough = 0.28
		p.discMetal = 0.88
	case "gold":
		p.discHex = "#e4b949"
		p.discRough = 0.20
		p.discMetal = 0.94
		p.finialHex = "#ecc456"
		p.finialRough = 0.20
		p.finialMetal = 0.94
	case "aged":
		p.discHex = "#798569"
		p.discRough = 0.52
		p.discMetal = 0.72
		p.finialHex = "#7e7854"
		p.finialRough = 0.54
		p.finialMetal = 0.68
	case "lacquer":
		p.discHex = "#633c26"
		p.discRough = 0.22
		p.discMetal = 0.58
		p.frameRough = float32(math.Min(float64(p.frameRough), 0.24))
	case "iron":
		p.discHex = "#4e545b"
		p.discRough = 0.46
		p.discMetal = 0.86
		p.finialHex = "#464b52"
		p.finialRough = 0.48
		p.finialMetal = 0.84
	}

	return p
}

func mgngBuild(opts mgngOptions) (*scenemodel.Built, mgngReport, error) {
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mgngReport{}, fmt.Errorf("gen mesh gong: scale must be finite and > 0, got %v", opts.Scale)
	}
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mgngDefaultPreset
	}
	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mgngDefaultFinish
	}

	b := mgngNewBuckets()
	rng := mgngNewRNG(opts.Seed)
	gongCount := 1

	switch preset {
	case "temple":
		mgngBuildTemple(b, opts, rng)
	case "dojo":
		mgngBuildDojo(b, opts, rng)
	case "symphonic":
		mgngBuildSymphonic(b, opts, rng)
	case "gamelan":
		gongCount = 3
		mgngBuildGamelan(b, opts, rng)
	case "tabletop":
		mgngBuildTabletop(b, opts, rng)
	case "war":
		mgngBuildWar(b, opts, rng)
	default:
		return nil, mgngReport{}, fmt.Errorf("gen mesh gong: unknown style %q", preset)
	}

	// Apply uniform scale to all positions (unit normals are preserved under uniform scale).
	if math.Abs(opts.Scale-1.0) > 1e-9 {
		sc := float32(opts.Scale)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i] = sub.positions[i].Scale(sc)
			}
		}
	}

	// Ground the entire assembly so the lowest vertex sits cleanly at Y = 0.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, pos := range sub.positions {
			if float64(pos.Y) < minY {
				minY = float64(pos.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mgngPaletteFor(preset, finish)
	specs := []mgngMaterialSpec{
		{name: "gong_disc", sub: b.disc, hex: pal.discHex, roughness: pal.discRough, metallic: pal.discMetal},
		{name: "gong_frame", sub: b.frame, hex: pal.frameHex, roughness: pal.frameRough, metallic: pal.frameMetal},
		{name: "gong_cord", sub: b.cord, hex: pal.cordHex, roughness: pal.cordRough, metallic: 0.02},
		{name: "gong_finial", sub: b.finial, hex: pal.finialHex, roughness: pal.finialRough, metallic: pal.finialMetal},
		{name: "gong_mallet_handle", sub: b.malletHandle, hex: pal.malletWoodHex, roughness: pal.malletWoodRough, metallic: 0.04},
		{name: "gong_mallet_felt", sub: b.malletFelt, hex: pal.malletFeltHex, roughness: pal.malletFeltRough, metallic: 0.0},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 || len(sp.sub.indices) == 0 {
			continue
		}
		col := mgngParseHexLinear(sp.hex)
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name:        sp.name,
			DoubleSided: sp.name == "gong_disc", // seen from both sides
			BaseColor: math3d.Vec4{
				X: float32(col[0]),
				Y: float32(col[1]),
				Z: float32(col[2]),
				W: 1.0,
			},
			Roughness: sp.roughness,
			Metallic:  sp.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sp.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gong")
	if err := root.AddChild(node); err != nil {
		return nil, mgngReport{}, fmt.Errorf("gen mesh gong: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gong": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gong",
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

	rep := mgngReport{
		Preset:    preset,
		Finish:    finish,
		Scale:     opts.Scale,
		Mallet:    opts.Mallet,
		Boss:      opts.Boss,
		Tassels:   opts.Tassels,
		Seed:      opts.Seed,
		GongCount: gongCount,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgngCleanVec3(bMin),
		BoundsMax: mgngCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgngWriteGLB(outPath string, opts mgngOptions) (mgngReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgngReport{}, errors.New("gen mesh gong: output path is required")
	}

	built, rep, err := mgngBuild(opts)
	if err != nil {
		return mgngReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgngReport{}, fmt.Errorf("gen mesh gong: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgngReport{}, fmt.Errorf("gen mesh gong: mkdir: %w", err)
	}
	if err := mgngWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgngReport{}, fmt.Errorf("gen mesh gong: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mgngWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgong-*.tmp")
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

// --- Preset Builders ---

// mgngBuildTemple builds a grand East-Asian ceremonial lacquered wooden temple gong stand
// with upturned dragon-scroll top crossbar, crimson suspension cords, large hammered gong,
// optional silk tassels, and resting padded mallet on a gilded side hook.
func mgngBuildTemple(b *mgngBuckets, opts mgngOptions, rng *mgngRNG) {
	postX := 0.58
	beamY := 1.62
	gongY := 0.96
	gongR := 0.46

	// Stepped carved trestle feet on left and right, grounded at y = 0.
	for _, sign := range []float64{-1, 1} {
		px := sign * postX
		// Ground runner shoe
		mgngAddBox(b.frame, mgngV(px, 0.04, 0), mgngV(0.14, 0.08, 0.68), 0, 0)
		// Stepped upper plinth block
		mgngAddBox(b.frame, mgngV(px, 0.11, 0), mgngV(0.12, 0.06, 0.48), 0, 0)
		// Curved upturned scroll-toes front and back
		for _, zs := range []float64{-1, 1} {
			toePts := []math3d.Vec3{
				mgngV(px, 0.045, zs*0.30),
				mgngV(px, 0.06, zs*0.36),
				mgngV(px, 0.10, zs*0.39),
			}
			mgngAddSweepTube(b.frame, toePts, []float64{0.036, 0.028, 0.020}, 10, true)
			mgngAddSphere(b.finial, mgngV(px, 0.105, zs*0.395), 0.024, 0.024, 0.024, 8, 12)
		}

		// Tapered lacquered upright pillar
		mgngAddCylinder(b.frame, mgngV(px, 0.14, 0), mgngV(px, beamY, 0), 0.052, 0.044, 16, true, true)
		// Gilded base and capital collars
		mgngAddTorus(b.finial, mgngV(px, 0.16, 0), 0.056, 0.012, 16, 8, 'y')
		mgngAddTorus(b.finial, mgngV(px, beamY-0.06, 0), 0.048, 0.012, 16, 8, 'y')

		// Knee braces linking upright to sill and upper crossbar
		mgngAddCylinder(b.frame, mgngV(px, 0.32, 0), mgngV(px-sign*0.16, 0.14, 0), 0.022, 0.022, 10, true, true)
		mgngAddCylinder(b.frame, mgngV(px, beamY-0.22, 0), mgngV(px-sign*0.18, beamY-0.03, 0), 0.022, 0.022, 10, true, true)
		mgngAddSphere(b.finial, mgngV(px-sign*0.18, beamY-0.03, 0), 0.025, 0.025, 0.025, 8, 10)
	}

	// Lower tie sill bar between feet
	mgngAddBox(b.frame, mgngV(0, 0.11, 0), mgngV(postX*2-0.06, 0.06, 0.08), 0, 0)
	// Lower sub-crossbar just beneath the arched lintel
	mgngAddBox(b.frame, mgngV(0, beamY-0.09, 0), mgngV(postX*2+0.12, 0.045, 0.065), 0, 0)

	// Arched dragon-scroll top crossbar with upturned eaves
	archPts := make([]math3d.Vec3, 0, 15)
	archRadii := make([]float64, 0, 15)
	for i := 0; i <= 14; i++ {
		t := float64(i)/14.0*2.0 - 1.0 // -1 .. 1
		x := t * 0.86
		// Gentle arch in center, swooping upward into dragon-scroll tips at ends
		arch := 0.08 * math.Cos(t*math.Pi*0.5)
		upturn := 0.18 * math.Pow(math.Abs(t), 3.0)
		y := beamY + arch + upturn
		r := 0.052 - 0.014*math.Abs(t)
		archPts = append(archPts, mgngV(x, y, 0))
		archRadii = append(archRadii, r)
	}
	mgngAddSweepTube(b.frame, archPts, archRadii, 14, true)

	// Gilded dragon-scroll end finials & central crest medallion
	for _, sign := range []float64{-1, 1} {
		tip := mgngV(sign*0.87, beamY+0.19, 0)
		mgngAddSphere(b.finial, tip, 0.045, 0.045, 0.045, 10, 14)
		// Upturned curl horn
		horn := []math3d.Vec3{
			tip,
			mgngV(sign*0.92, beamY+0.25, 0),
			mgngV(sign*0.88, beamY+0.30, 0),
		}
		mgngAddSweepTube(b.finial, horn, []float64{0.022, 0.015, 0.008}, 10, true)
	}
	// Central crest lotus orb on top of arch
	mgngAddCylinder(b.finial, mgngV(0, beamY+0.09, 0), mgngV(0, beamY+0.17, 0), 0.045, 0.024, 14, true, true)
	mgngAddSphere(b.finial, mgngV(0, beamY+0.21, 0), 0.042, 0.055, 0.042, 10, 14)

	// Hammered bronze gong disc + suspension cords
	mgngAddGongDisc(b.disc, b.finial, mgngV(0, gongY, 0), gongR, 0.022, 0.058, opts.Boss, 0.004, rng)
	mgngAddSuspensionCords(b.cord, b.finial, mgngV(0, gongY, 0), gongR, beamY-0.09, 0.012, rng)

	// Optional crimson silk hanging tassels from the upturned eaves
	if opts.Tassels {
		for _, sign := range []float64{-1, 1} {
			mgngAddTassel(b.cord, b.finial, mgngV(sign*0.79, beamY+0.10, 0), 0.30, 1.0, rng)
		}
	}

	// Optional padded mallet resting on a gilded side hook on the right pillar
	if opts.Mallet {
		hookPos := mgngV(postX+0.05, 0.96, 0.04)
		mgngAddSweepTube(b.finial, []math3d.Vec3{
			mgngV(postX+0.02, 0.96, 0.0),
			mgngV(postX+0.08, 0.96, 0.05),
			mgngV(postX+0.08, 1.01, 0.07),
		}, []float64{0.011, 0.010, 0.009}, 8, true)
		mgngAddMallet(b.malletHandle, b.malletFelt, b.finial, hookPos, mgngV(0.06, -0.98, 0.02), 0.44, 0.058, false)
	}
}

// mgngBuildDojo builds an austere dark-cedar Japanese martial-arts tournament gong
// on heavy mortised trestle legs with torii-inspired double top lintel.
func mgngBuildDojo(b *mgngBuckets, opts mgngOptions, rng *mgngRNG) {
	postX := 0.54
	beamY := 1.48
	gongY := 0.88
	gongR := 0.42

	// Heavy mortised dark-cedar trestle feet with angled A-braces
	for _, sign := range []float64{-1, 1} {
		px := sign * postX
		// Heavy square foot beam
		mgngAddBox(b.frame, mgngV(px, 0.045, 0), mgngV(0.11, 0.09, 0.66), 0, 0)
		// Square mortised upright post
		mgngAddBox(b.frame, mgngV(px, 0.09+0.72, 0), mgngV(0.085, 1.44, 0.085), 0, 0)
		// Front and rear diagonal trestle struts
		for _, zs := range []float64{-1, 1} {
			mgngAddCylinder(b.frame, mgngV(px, 0.08, zs*0.26), mgngV(px, 0.42, zs*0.04), 0.032, 0.028, 8, true, true)
		}
		// Pegged tenon wedges protruding outside posts
		mgngAddBox(b.finial, mgngV(px+sign*0.06, beamY-0.12, 0), mgngV(0.04, 0.035, 0.035), 0, 0)
	}

	// Lower stretcher beam
	mgngAddBox(b.frame, mgngV(0, 0.14, 0), mgngV(postX*2+0.12, 0.065, 0.065), 0, 0)

	// Torii-style double lintel: nuki (lower tie beam) + kasagi (wider beveled top cap)
	mgngAddBox(b.frame, mgngV(0, beamY-0.12, 0), mgngV(postX*2+0.28, 0.06, 0.065), 0, 0)
	mgngAddBox(b.frame, mgngV(0, beamY+0.04, 0), mgngV(postX*2+0.44, 0.075, 0.105), 0, 0)
	// Center strut tablet (gakuzuka) between lintels
	mgngAddBox(b.frame, mgngV(0, beamY-0.04, 0), mgngV(0.11, 0.12, 0.07), 0, 0)
	// Iron corner plates
	for _, sign := range []float64{-1, 1} {
		mgngAddBox(b.finial, mgngV(sign*(postX+0.22), beamY+0.04, 0), mgngV(0.03, 0.08, 0.11), 0, 0)
	}

	mgngAddGongDisc(b.disc, b.finial, mgngV(0, gongY, 0), gongR, 0.020, 0.052, opts.Boss, 0.0035, rng)
	mgngAddSuspensionCords(b.cord, b.finial, mgngV(0, gongY, 0), gongR, beamY-0.15, 0.011, rng)

	if opts.Tassels {
		for _, sign := range []float64{-1, 1} {
			mgngAddTassel(b.cord, b.finial, mgngV(sign*(postX+0.14), beamY-0.14, 0), 0.24, 0.85, rng)
		}
	}

	if opts.Mallet {
		// Wooden striker resting on pegged side bracket
		mgngAddBox(b.frame, mgngV(postX+0.07, 0.86, 0.03), mgngV(0.08, 0.025, 0.07), 0, 0)
		mgngAddMallet(b.malletHandle, b.malletFelt, b.finial, mgngV(postX+0.08, 0.88, 0.03), mgngV(0.04, -0.99, 0.0), 0.40, 0.048, true)
	}
}

// mgngBuildSymphonic builds a modern black tubular-steel wheeled orchestral tam-tam stand
// with four casters, heavy concert gong, and felt bass mallet.
func mgngBuildSymphonic(b *mgngBuckets, opts mgngOptions, rng *mgngRNG) {
	halfW := 0.66
	topY := 1.88
	baseY := 0.14
	gongY := 1.06
	gongR := 0.54
	tubeR := 0.024

	// Four swiveling caster wheels at corners of H-frame base
	for _, xs := range []float64{-1, 1} {
		px := xs * halfW
		// Longitudinal base foot bar
		mgngAddCylinder(b.frame, mgngV(px, baseY, -0.34), mgngV(px, baseY, 0.34), tubeR, tubeR, 12, true, true)
		for _, zs := range []float64{-1, 1} {
			wz := zs * 0.29
			// Caster stem & fork
			mgngAddCylinder(b.finial, mgngV(px, baseY, wz), mgngV(px, 0.055, wz), 0.014, 0.012, 10, true, true)
			// Caster wheel tire (torus) + hub
			mgngAddTorus(b.frame, mgngV(px, 0.045, wz), 0.032, 0.013, 14, 8, 'x')
			mgngAddCylinder(b.finial, mgngV(px-0.016, 0.045, wz), mgngV(px+0.016, 0.045, wz), 0.012, 0.012, 10, true, true)
		}
		// Vertical tubular upright
		mgngAddCylinder(b.frame, mgngV(px, baseY, 0), mgngV(px, topY, 0), tubeR, tubeR, 14, true, true)
		// Diagonal gusset braces at bottom and top
		mgngAddCylinder(b.frame, mgngV(px, baseY, -0.22), mgngV(px, baseY+0.26, 0), 0.016, 0.016, 10, true, true)
		mgngAddCylinder(b.frame, mgngV(px, baseY, 0.22), mgngV(px, baseY+0.26, 0), 0.016, 0.016, 10, true, true)
		mgngAddCylinder(b.frame, mgngV(px, topY-0.24, 0), mgngV(px-xs*0.24, topY, 0), 0.016, 0.016, 10, true, true)
		// Chrome corner elbow joints
		mgngAddSphere(b.finial, mgngV(px, topY, 0), 0.032, 0.032, 0.032, 8, 12)
		mgngAddSphere(b.finial, mgngV(px, baseY, 0), 0.030, 0.030, 0.030, 8, 12)
	}

	// Lower and upper horizontal steel crossbars
	mgngAddCylinder(b.frame, mgngV(-halfW, baseY, 0), mgngV(halfW, baseY, 0), tubeR, tubeR, 12, true, true)
	mgngAddCylinder(b.frame, mgngV(-halfW, topY, 0), mgngV(halfW, topY, 0), tubeR*1.08, tubeR*1.08, 14, true, true)

	// Concert tam-tam / orchestral gong disc
	mgngAddGongDisc(b.disc, b.finial, mgngV(0, gongY, 0), gongR, 0.020, 0.072, opts.Boss, 0.0028, rng)
	mgngAddSuspensionCords(b.cord, b.finial, mgngV(0, gongY, 0), gongR, topY-0.02, 0.010, rng)

	if opts.Tassels {
		for _, sign := range []float64{-1, 1} {
			mgngAddTassel(b.cord, b.finial, mgngV(sign*(halfW-0.08), topY-0.02, 0), 0.26, 0.90, rng)
		}
	}

	if opts.Mallet {
		// Tubular mallet holster ring on right upright + heavy concert felt beater
		mgngAddTorus(b.finial, mgngV(halfW+0.06, 1.04, 0.02), 0.036, 0.008, 14, 8, 'y')
		mgngAddMallet(b.malletHandle, b.malletFelt, b.finial, mgngV(halfW+0.06, 1.08, 0.02), mgngV(0.02, -0.99, 0.01), 0.46, 0.068, false)
	}
}

// mgngBuildGamelan builds a carved Javanese teakwood ceremonial rack suspending
// 3 graduated bossed bronze gongs in a row.
func mgngBuildGamelan(b *mgngBuckets, opts mgngOptions, rng *mgngRNG) {
	halfW := 0.98
	beamY := 1.38

	// Stepped carved teakwood plinth runners and end pillars
	for _, sign := range []float64{-1, 1} {
		px := sign * halfW
		mgngAddBox(b.frame, mgngV(px, 0.04, 0), mgngV(0.16, 0.08, 0.56), 0, 0)
		mgngAddBox(b.frame, mgngV(px, 0.11, 0), mgngV(0.13, 0.06, 0.40), 0, 0)
		// Carved octagonal-style tapered end pillar
		mgngAddCylinder(b.frame, mgngV(px, 0.14, 0), mgngV(px, beamY+0.08, 0), 0.055, 0.044, 8, true, true)
		// Gilded lotus cap and rings
		mgngAddTorus(b.finial, mgngV(px, 0.18, 0), 0.060, 0.013, 14, 8, 'y')
		mgngAddTorus(b.finial, mgngV(px, beamY, 0), 0.050, 0.012, 14, 8, 'y')
		mgngAddSphere(b.finial, mgngV(px, beamY+0.13, 0), 0.048, 0.060, 0.048, 10, 12)
	}

	// Lower carved base stretcher
	mgngAddBox(b.frame, mgngV(0, 0.09, 0), mgngV(halfW*2, 0.07, 0.14), 0, 0)
	// Double horizontal suspension beams with scalloped gilded center crest
	mgngAddBox(b.frame, mgngV(0, beamY-0.08, 0), mgngV(halfW*2+0.12, 0.05, 0.075), 0, 0)
	mgngAddBox(b.frame, mgngV(0, beamY+0.04, 0), mgngV(halfW*2+0.30, 0.065, 0.09), 0, 0)

	// Carved gilded crest arches along top bar
	for i := -2; i <= 2; i++ {
		cx := float64(i) * 0.38
		h := 0.06 + 0.05*(1.0-math.Abs(float64(i))/3.0)
		mgngAddSphere(b.finial, mgngV(cx, beamY+0.08+h*0.4, 0), 0.042, h, 0.032, 8, 10)
	}

	// 3 graduated bronze gongs in a row: left (medium), center (large), right (smaller)
	type gongSpec struct {
		x float64
		y float64
		r float64
	}
	gongs := []gongSpec{
		{x: -0.60, y: 0.78, r: 0.27},
		{x: 0.00, y: 0.74, r: 0.34},
		{x: 0.58, y: 0.80, r: 0.24},
	}
	for _, gs := range gongs {
		mgngAddGongDisc(b.disc, b.finial, mgngV(gs.x, gs.y, 0), gs.r, 0.018, 0.048, opts.Boss, 0.0032, rng)
		mgngAddSuspensionCords(b.cord, b.finial, mgngV(gs.x, gs.y, 0), gs.r, beamY-0.10, 0.009, rng)
	}

	if opts.Tassels {
		for _, sign := range []float64{-1, 1} {
			mgngAddTassel(b.cord, b.finial, mgngV(sign*(halfW+0.11), beamY+0.01, 0), 0.26, 0.9, rng)
		}
		// Smaller inner separator tassels
		mgngAddTassel(b.cord, b.finial, mgngV(-0.33, beamY-0.10, 0), 0.16, 0.6, rng)
		mgngAddTassel(b.cord, b.finial, mgngV(0.32, beamY-0.10, 0), 0.16, 0.6, rng)
	}

	if opts.Mallet {
		// Gamelan padded mallet resting horizontally on the front base ledge
		mgngAddMallet(b.malletHandle, b.malletFelt, b.finial, mgngV(-0.18, 0.16, 0.09), mgngV(1.0, 0.0, 0.0), 0.36, 0.046, false)
	}
}

// mgngBuildTabletop builds a compact rosewood desktop meditation gong with miniature mallet.
func mgngBuildTabletop(b *mgngBuckets, opts mgngOptions, rng *mgngRNG) {
	postX := 0.145
	archY := 0.34
	gongY := 0.185
	gongR := 0.108

	// Compact sculpted rosewood base feet and sill
	for _, sign := range []float64{-1, 1} {
		px := sign * postX
		mgngAddBox(b.frame, mgngV(px, 0.012, 0), mgngV(0.032, 0.024, 0.14), 0, 0)
		mgngAddCylinder(b.frame, mgngV(px, 0.024, 0), mgngV(px, archY-0.02, 0), 0.012, 0.010, 12, true, true)
		mgngAddTorus(b.finial, mgngV(px, 0.032, 0), 0.014, 0.003, 12, 6, 'y')
	}
	mgngAddBox(b.frame, mgngV(0, 0.018, 0), mgngV(postX*2+0.02, 0.018, 0.032), 0, 0)

	// Gentle crescent arched rosewood top rail
	pts := make([]math3d.Vec3, 0, 11)
	radii := make([]float64, 0, 11)
	for i := 0; i <= 10; i++ {
		t := float64(i)/10.0*2.0 - 1.0
		x := t * 0.195
		y := archY + 0.022*math.Cos(t*math.Pi*0.5) + 0.026*math.Pow(math.Abs(t), 2.5)
		pts = append(pts, mgngV(x, y, 0))
		radii = append(radii, 0.012-0.003*math.Abs(t))
	}
	mgngAddSweepTube(b.frame, pts, radii, 10, true)

	// Brass end caps
	for _, sign := range []float64{-1, 1} {
		mgngAddSphere(b.finial, mgngV(sign*0.198, archY+0.027, 0), 0.012, 0.012, 0.012, 8, 10)
	}

	mgngAddGongDisc(b.disc, b.finial, mgngV(0, gongY, 0), gongR, 0.007, 0.016, opts.Boss, 0.0012, rng)
	mgngAddSuspensionCords(b.cord, b.finial, mgngV(0, gongY, 0), gongR, archY+0.012, 0.0032, rng)

	if opts.Tassels {
		for _, sign := range []float64{-1, 1} {
			mgngAddTassel(b.cord, b.finial, mgngV(sign*0.18, archY+0.012, 0), 0.075, 0.28, rng)
		}
	}

	if opts.Mallet {
		// Miniature mallet resting across the front of the rosewood base
		mgngAddMallet(b.malletHandle, b.malletFelt, b.finial, mgngV(-0.08, 0.036, 0.045), mgngV(1.0, 0.0, 0.0), 0.16, 0.018, false)
	}
}

// mgngBuildWar builds a massive battle-scarred iron-and-bronze war-camp signal gong
// hung from a lashed timber A-frame tripod.
func mgngBuildWar(b *mgngBuckets, opts mgngOptions, rng *mgngRNG) {
	apex := mgngV(0, 2.24, -0.05)
	beamY := 1.72
	gongY := 0.98
	gongR := 0.56

	// Three heavy rough-hewn tripod legs: front-left, front-right, and rear stabilizer
	legBases := []math3d.Vec3{
		mgngV(-0.88, 0.0, 0.30),
		mgngV(0.88, 0.0, 0.30),
		mgngV(0.0, 0.0, -0.92),
	}
	for _, base := range legBases {
		// Extend slightly past the apex for authentic lashed-log overhang
		dir := apex.Sub(base)
		tip := apex.Add(dir.Scale(0.10))
		mgngAddCylinder(b.frame, base, tip, 0.074, 0.054, 10, true, true)
		// Iron ground ferrules at leg bottoms
		mgngAddCylinder(b.finial, base, base.Add(dir.Scale(0.07)), 0.078, 0.074, 10, true, true)
	}

	// Heavy rope lashing bundle at the tripod apex
	for i := 0; i < 4; i++ {
		ly := 2.12 + float64(i)*0.035
		mgngAddTorus(b.cord, mgngV(0, ly, -0.05), 0.115, 0.022, 16, 8, 'y')
	}

	// Heavy horizontal timber cross-beam lashed across the two front legs
	// Interpolate X/Z along front legs at y = beamY
	tBeam := beamY / 2.24
	frontX := 0.88 * (1.0 - tBeam)
	frontZ := 0.30*(1.0-tBeam) - 0.05*tBeam
	beamHalf := frontX + 0.56
	mgngAddCylinder(b.frame, mgngV(-beamHalf, beamY, frontZ), mgngV(beamHalf, beamY, frontZ), 0.058, 0.058, 10, true, true)

	// Rope lashings + iron end bands on cross-beam
	for _, sign := range []float64{-1, 1} {
		lx := sign * frontX
		mgngAddTorus(b.cord, mgngV(lx, beamY, frontZ), 0.088, 0.020, 14, 8, 'z')
		mgngAddTorus(b.cord, mgngV(lx, beamY, frontZ), 0.088, 0.020, 14, 8, 'x')
		// Iron end caps with spikes
		mgngAddCylinder(b.finial, mgngV(sign*(beamHalf-0.06), beamY, frontZ), mgngV(sign*beamHalf, beamY, frontZ), 0.063, 0.060, 10, true, true)
		mgngAddCylinder(b.finial, mgngV(sign*beamHalf, beamY, frontZ), mgngV(sign*(beamHalf+0.11), beamY, frontZ), 0.032, 0.004, 10, true, true)
	}

	// Massive battle-scarred gong disc (stronger hammered dimples)
	mgngAddGongDisc(b.disc, b.finial, mgngV(0, gongY, frontZ), gongR, 0.028, 0.082, opts.Boss, 0.0075, rng)
	mgngAddSuspensionCords(b.cord, b.finial, mgngV(0, gongY, frontZ), gongR, beamY-0.04, 0.016, rng)

	if opts.Tassels {
		for _, sign := range []float64{-1, 1} {
			mgngAddTassel(b.cord, b.finial, mgngV(sign*(beamHalf-0.14), beamY-0.04, frontZ), 0.38, 1.15, rng)
		}
	}

	if opts.Mallet {
		// Heavy war-club mallet propped against the right front tripod leg
		mgngAddMallet(b.malletHandle, b.malletFelt, b.finial, mgngV(0.76, 0.68, 0.34), mgngV(-0.22, -0.96, -0.08), 0.68, 0.082, false)
	}
}

// --- Gong, Cord, Tassel, and Mallet Components ---

// mgngAddGongDisc builds a revolved hammered gong disc centered at center, facing +/-Z,
// with concentric lathe bands, optional central hammered boss dome, rolled outer lip rim,
// and upper suspension eyelet rings.
func mgngAddGongDisc(subDisc, subFinial *mgngSubmesh, center math3d.Vec3, radius, thickness, rimDepth float64, boss bool, hammerAmp float64, rng *mgngRNG) {
	radialSteps := 14
	angSegs := 36

	// Compute front/back Z profile at normalized radius u in [0, 1].
	// Profile has a front face (+Z), rolled outer rim extending toward -Z, and a recessed back face.
	profileZ := func(u float64, front bool) float64 {
		halfT := thickness * 0.5
		// Subtle concentric lathe ripples on the mid-field
		lathe := 0.0022 * radius * math.Sin(u*math.Pi*10.0)
		// Gentle dish curvature
		dish := 0.016 * radius * (1.0 - u*u)

		bossH := 0.0
		if boss && u < 0.27 {
			// Smooth hemispherical hammered dome boss with a crisp lathe collar groove at u=0.25..0.27
			if u < 0.24 {
				t := u / 0.24
				bossH = 0.135 * radius * math.Sqrt(math.Max(0, 1.0-t*t))
			} else {
				// Subtle collar groove around the boss perimeter
				bossH = -0.006 * radius * math.Sin((u-0.24)/0.03*math.Pi)
			}
		}

		if front {
			return halfT + dish + bossH + lathe
		}
		// Back side follows the boss recess and stays thinner
		return -halfT + dish*0.5 + bossH*0.55 - lathe*0.4
	}

	// Build front and back revolved faces with deterministic hammered dimples.
	for _, front := range []bool{true, false} {
		baseIdx := uint32(len(subDisc.positions))
		// Center apex vertex
		cZ := profileZ(0, front)
		cNorm := math3d.Vec3{X: 0, Y: 0, Z: 1}
		if !front {
			cNorm.Z = -1
		}
		subDisc.positions = append(subDisc.positions, math3d.Vec3{
			X: center.X,
			Y: center.Y,
			Z: center.Z + float32(cZ),
		})
		subDisc.normals = append(subDisc.normals, cNorm)
		subDisc.uvs = append(subDisc.uvs, math3d.Vec2{X: 0.5, Y: 0.5})

		for ir := 1; ir <= radialSteps; ir++ {
			u := float64(ir) / float64(radialSteps)
			r := u * radius
			zBase := profileZ(u, front)

			// Compute radial slope for smooth normal
			du := 0.01
			uPrev := math.Max(0, u-du)
			uNext := math.Min(1, u+du)
			dzdr := (profileZ(uNext, front) - profileZ(uPrev, front)) / ((uNext - uPrev) * radius)

			for ia := 0; ia <= angSegs; ia++ {
				theta := float64(ia) / float64(angSegs) * 2.0 * math.Pi
				ca, sa := math.Cos(theta), math.Sin(theta)

				// Deterministic hammered dimple modulation in mid-band (0.28 < u < 0.92)
				dimple := 0.0
				if front && u > 0.28 && u < 0.92 && ia < angSegs {
					dimple = rng.signed() * hammerAmp * radius
				}

				px := float64(center.X) + r*ca
				py := float64(center.Y) + r*sa
				pz := float64(center.Z) + zBase + dimple

				var n math3d.Vec3
				if front {
					n = math3d.Vec3{X: float32(-dzdr * ca), Y: float32(-dzdr * sa), Z: 1}.Norm()
				} else {
					n = math3d.Vec3{X: float32(dzdr * ca), Y: float32(dzdr * sa), Z: -1}.Norm()
				}

				subDisc.positions = append(subDisc.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
				subDisc.normals = append(subDisc.normals, n)
				subDisc.uvs = append(subDisc.uvs, math3d.Vec2{
					X: float32(0.5 + 0.5*u*ca),
					Y: float32(0.5 + 0.5*u*sa),
				})
			}
		}

		ringStride := uint32(angSegs + 1)
		// Center fan
		for ia := 0; ia < angSegs; ia++ {
			v1 := baseIdx + 1 + uint32(ia)
			v2 := baseIdx + 1 + uint32(ia+1)
			if front {
				subDisc.indices = append(subDisc.indices, baseIdx, v1, v2)
			} else {
				subDisc.indices = append(subDisc.indices, baseIdx, v2, v1)
			}
		}
		// Concentric quads
		for ir := 1; ir < radialSteps; ir++ {
			r0 := baseIdx + 1 + uint32(ir-1)*ringStride
			r1 := baseIdx + 1 + uint32(ir)*ringStride
			for ia := 0; ia < angSegs; ia++ {
				a := r0 + uint32(ia)
				b := r0 + uint32(ia+1)
				c := r1 + uint32(ia)
				d := r1 + uint32(ia+1)
				if front {
					subDisc.indices = append(subDisc.indices, a, c, b, b, c, d)
				} else {
					subDisc.indices = append(subDisc.indices, a, b, c, b, d, c)
				}
			}
		}
	}

	// Rolled cylindrical outer lip rim extending backward by rimDepth
	zFrontRim := float64(center.Z) + profileZ(1.0, true)
	zBackRim := float64(center.Z) + profileZ(1.0, false) - rimDepth
	mgngAddOpenLipBand(subDisc, center, radius, radius*0.97, zFrontRim, zBackRim, angSegs)

	// Two small brass/metal suspension eyelet rings near the upper rim
	for _, sign := range []float64{-1, 1} {
		ang := math.Pi*0.5 + sign*0.42
		ex := float64(center.X) + (radius*0.86)*math.Cos(ang)
		ey := float64(center.Y) + (radius*0.86)*math.Sin(ang)
		ez := float64(center.Z) - rimDepth*0.25
		mgngAddTorus(subFinial, mgngV(ex, ey, ez), radius*0.045, radius*0.014, 12, 6, 'z')
	}
}

func mgngAddOpenLipBand(sub *mgngSubmesh, center math3d.Vec3, rFront, rBack, zFront, zBack float64, segs int) {
	// Outer wall
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		theta := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(theta), math.Sin(theta)
		n := math3d.Vec3{X: float32(ca), Y: float32(sa), Z: 0}
		u := float32(i) / float32(segs)

		sub.positions = append(sub.positions,
			math3d.Vec3{X: center.X + float32(rFront*ca), Y: center.Y + float32(rFront*sa), Z: float32(zFront)},
			math3d.Vec3{X: center.X + float32(rBack*ca), Y: center.Y + float32(rBack*sa), Z: float32(zBack)},
		)
		sub.normals = append(sub.normals, n, n)
		sub.uvs = append(sub.uvs, math3d.Vec2{X: u, Y: 0}, math3d.Vec2{X: u, Y: 1})
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		sub.indices = append(sub.indices, a, b, c, b, d, c)
	}

	// Inner rolled lip return + back edge bevel so rim looks thick from behind
	innerR := rBack * 0.93
	baseIn := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		theta := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(theta), math.Sin(theta)
		u := float32(i) / float32(segs)
		sub.positions = append(sub.positions,
			math3d.Vec3{X: center.X + float32(rBack*ca), Y: center.Y + float32(rBack*sa), Z: float32(zBack)},
			math3d.Vec3{X: center.X + float32(innerR*ca), Y: center.Y + float32(innerR*sa), Z: float32(zBack)},
		)
		nBack := math3d.Vec3{X: 0, Y: 0, Z: -1}
		sub.normals = append(sub.normals, nBack, nBack)
		sub.uvs = append(sub.uvs, math3d.Vec2{X: u, Y: 0}, math3d.Vec2{X: u, Y: 1})
	}
	for i := 0; i < segs; i++ {
		a := baseIn + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		sub.indices = append(sub.indices, a, b, c, b, d, c)
	}
}

// mgngAddSuspensionCords connects the upper gong rim eyelets to the crossbar with
// braided suspension cords and gilded/metal hanging rings.
func mgngAddSuspensionCords(subCord, subFinial *mgngSubmesh, gongCenter math3d.Vec3, gongR, beamY, cordR float64, rng *mgngRNG) {
	for _, sign := range []float64{-1, 1} {
		ang := math.Pi*0.5 + sign*0.42
		eyeX := float64(gongCenter.X) + (gongR*0.86)*math.Cos(ang)
		eyeY := float64(gongCenter.Y) + (gongR*0.86)*math.Sin(ang)
		eyeZ := float64(gongCenter.Z)

		topX := float64(gongCenter.X) + sign*(gongR*0.52) + rng.signed()*0.003
		topY := beamY
		topZ := float64(gongCenter.Z)

		// Hanging ring mounted under the crossbar
		mgngAddTorus(subFinial, mgngV(topX, topY-cordR*1.8, topZ), cordR*2.4, cordR*0.7, 12, 6, 'z')
		// Twin braided cord loop (front & back strands)
		for _, zs := range []float64{-1, 1} {
			zOff := zs * cordR * 0.75
			mgngAddCylinder(subCord, mgngV(eyeX, eyeY, eyeZ+zOff), mgngV(topX, topY-cordR*2.2, topZ+zOff), cordR*0.72, cordR*0.72, 8, true, true)
		}
		// Decorative knot bead just above the eyelet
		mgngAddSphere(subCord, mgngV(eyeX, eyeY+cordR*3.2, eyeZ), cordR*1.6, cordR*1.8, cordR*1.6, 8, 10)
	}
}

// mgngAddTassel builds a hanging crimson silk tassel with gilded top bead, braided drop,
// ornate knot sphere, and flared silk fringe skirt.
func mgngAddTassel(subCord, subFinial *mgngSubmesh, anchor math3d.Vec3, length, scale float64, rng *mgngRNG) {
	swayX := rng.signed() * 0.008 * scale
	swayZ := rng.signed() * 0.008 * scale

	cordR := 0.006 * scale
	knotY := float64(anchor.Y) - length*0.42
	fringeTopY := knotY - 0.018*scale
	fringeBotY := float64(anchor.Y) - length

	// Top gilded cap bead
	mgngAddSphere(subFinial, anchor, 0.015*scale, 0.015*scale, 0.015*scale, 8, 10)
	// Braided cord drop
	mgngAddCylinder(subCord, anchor, mgngV(float64(anchor.X)+swayX*0.5, knotY, float64(anchor.Z)+swayZ*0.5), cordR, cordR, 8, true, true)
	// Ornate silk knot + gilded collar
	knotPos := mgngV(float64(anchor.X)+swayX*0.6, knotY, float64(anchor.Z)+swayZ*0.6)
	mgngAddSphere(subCord, knotPos, 0.020*scale, 0.024*scale, 0.020*scale, 8, 10)
	mgngAddTorus(subFinial, mgngV(float64(knotPos.X), fringeTopY+0.004*scale, float64(knotPos.Z)), 0.017*scale, 0.005*scale, 12, 6, 'y')
	// Flared silk fringe skirt
	mgngAddCylinder(subCord,
		mgngV(float64(anchor.X)+swayX*0.6, fringeTopY, float64(anchor.Z)+swayZ*0.6),
		mgngV(float64(anchor.X)+swayX, fringeBotY, float64(anchor.Z)+swayZ),
		0.015*scale, 0.036*scale, 12, true, true)
}

// mgngAddMallet builds a turned wooden mallet handle with gilded collar and padded cream felt head.
func mgngAddMallet(subHandle, subFelt, subFinial *mgngSubmesh, start, dir math3d.Vec3, length, headR float64, woodenHead bool) {
	d := dir.Norm()
	end := start.Add(d.Scale(float32(length)))
	handleR0 := headR * 0.22
	handleR1 := headR * 0.28

	// Turned wooden handle shaft
	mgngAddCylinder(subHandle, start, end, handleR0, handleR1, 12, true, true)
	// Turned grip pommel knob at tail end
	mgngAddSphere(subHandle, end, handleR1*1.35, handleR1*1.35, handleR1*1.35, 8, 10)
	// Decorative brass collar near head
	collarPos := start.Add(d.Scale(float32(headR * 1.15)))
	mgngAddCylinder(subFinial, collarPos.Sub(d.Scale(float32(headR*0.18))), collarPos.Add(d.Scale(float32(headR*0.18))), handleR0*1.35, handleR0*1.35, 12, true, true)

	// Padded felt head (or slightly firmer hardwood/wrapped striker head)
	headCenter := start.Sub(d.Scale(float32(headR * 0.25)))
	if woodenHead {
		mgngAddSphere(subFelt, headCenter, headR*0.92, headR*0.92, headR*0.92, 10, 14)
	} else {
		mgngAddSphere(subFelt, headCenter, headR, headR*1.08, headR, 12, 16)
	}
}

// --- Low-level Geometry Primitives ---

func mgngV(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mgngAddBox(sub *mgngSubmesh, center, size math3d.Vec3, rotY, rotZ float64) {
	hx, hy, hz := float64(size.X)*0.5, float64(size.Y)*0.5, float64(size.Z)*0.5
	cy, sy := math.Cos(rotY), math.Sin(rotY)
	cz, sz := math.Cos(rotZ), math.Sin(rotZ)

	rot := func(x, y, z float64) math3d.Vec3 {
		// Rotate Z then Y
		xz := x*cz - y*sz
		yz := x*sz + y*cz
		xy := xz*cy + z*sy
		zy := -xz*sy + z*cy
		return math3d.Vec3{X: float32(xy), Y: float32(yz), Z: float32(zy)}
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
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		base := uint32(len(sub.positions))
		rn := rot(f.n[0], f.n[1], f.n[2]).Norm()
		for i := 0; i < 4; i++ {
			rv := rot(f.v[i][0], f.v[i][1], f.v[i][2])
			sub.positions = append(sub.positions, center.Add(rv))
			sub.normals = append(sub.normals, rn)
			sub.uvs = append(sub.uvs, uvs[i])
		}
		sub.indices = append(sub.indices, base, base+1, base+2, base, base+2, base+3)
	}
}

func mgngOrthoBasis(axis math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(axis.Dot(up))) > 0.95 {
		up = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := up.Cross(axis).Norm()
	v := axis.Cross(u).Norm()
	return u, v
}

func mgngAddCylinder(sub *mgngSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	diff := p1.Sub(p0)
	length := float64(diff.Len())
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := diff.Scale(float32(1.0 / length))
	uVec, vVec := mgngOrthoBasis(axis)

	slope := (r0 - r1) / length
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		theta := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := float32(math.Cos(theta)), float32(math.Sin(theta))
		radial := uVec.Scale(ca).Add(vVec.Scale(sa))
		n := radial.Add(axis.Scale(float32(slope))).Norm()
		u := float32(i) / float32(segs)

		sub.positions = append(sub.positions,
			p0.Add(radial.Scale(float32(r0))),
			p1.Add(radial.Scale(float32(r1))),
		)
		sub.normals = append(sub.normals, n, n)
		sub.uvs = append(sub.uvs, math3d.Vec2{X: u, Y: 0}, math3d.Vec2{X: u, Y: 1})
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		sub.indices = append(sub.indices, a, c, b, b, c, d)
	}

	if cap0 && r0 > 1e-6 {
		n0 := axis.Scale(-1)
		cIdx := uint32(len(sub.positions))
		sub.positions = append(sub.positions, p0)
		sub.normals = append(sub.normals, n0)
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(theta)), float32(math.Sin(theta))
			radial := uVec.Scale(ca).Add(vVec.Scale(sa))
			sub.positions = append(sub.positions, p0.Add(radial.Scale(float32(r0))))
			sub.normals = append(sub.normals, n0)
			sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			sub.indices = append(sub.indices, cIdx, cIdx+1+uint32(i+1), cIdx+1+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := axis
		cIdx := uint32(len(sub.positions))
		sub.positions = append(sub.positions, p1)
		sub.normals = append(sub.normals, n1)
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(theta)), float32(math.Sin(theta))
			radial := uVec.Scale(ca).Add(vVec.Scale(sa))
			sub.positions = append(sub.positions, p1.Add(radial.Scale(float32(r1))))
			sub.normals = append(sub.normals, n1)
			sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			sub.indices = append(sub.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
		}
	}
}

func mgngAddSphere(sub *mgngSubmesh, center math3d.Vec3, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 3 {
		return
	}
	base := uint32(len(sub.positions))
	for ir := 0; ir <= rings; ir++ {
		v := float64(ir) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for is := 0; is <= segs; is++ {
			u := float64(is) / float64(segs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)

			nx, ny, nz := sp*ct, cp, sp*st
			pos := math3d.Vec3{
				X: center.X + float32(rx*nx),
				Y: center.Y + float32(ry*ny),
				Z: center.Z + float32(rz*nz),
			}
			norm := math3d.Vec3{
				X: float32(nx / math.Max(rx, 1e-5)),
				Y: float32(ny / math.Max(ry, 1e-5)),
				Z: float32(nz / math.Max(rz, 1e-5)),
			}.Norm()

			sub.positions = append(sub.positions, pos)
			sub.normals = append(sub.normals, norm)
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for ir := 0; ir < rings; ir++ {
		for is := 0; is < segs; is++ {
			a := base + uint32(ir)*stride + uint32(is)
			b := a + 1
			c := a + stride
			d := c + 1
			sub.indices = append(sub.indices, a, b, c, b, d, c)
		}
	}
}

func mgngAddTorus(sub *mgngSubmesh, center math3d.Vec3, majorR, minorR float64, majorSegs, minorSegs int, axis byte) {
	if majorSegs < 3 || minorSegs < 3 {
		return
	}
	base := uint32(len(sub.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)

			r := majorR + minorR*cp
			lx := r * ct
			ly := minorR * sp
			lz := r * st
			lnx := cp * ct
			lny := sp
			lnz := cp * st

			var pos, norm math3d.Vec3
			switch axis {
			case 'x':
				pos = math3d.Vec3{X: center.X + float32(ly), Y: center.Y + float32(lx), Z: center.Z + float32(lz)}
				norm = math3d.Vec3{X: float32(lny), Y: float32(lnx), Z: float32(lnz)}.Norm()
			case 'z':
				pos = math3d.Vec3{X: center.X + float32(lx), Y: center.Y + float32(lz), Z: center.Z + float32(ly)}
				norm = math3d.Vec3{X: float32(lnx), Y: float32(lnz), Z: float32(lny)}.Norm()
			default: // 'y'
				pos = math3d.Vec3{X: center.X + float32(lx), Y: center.Y + float32(ly), Z: center.Z + float32(lz)}
				norm = math3d.Vec3{X: float32(lnx), Y: float32(lny), Z: float32(lnz)}.Norm()
			}

			sub.positions = append(sub.positions, pos)
			sub.normals = append(sub.normals, norm)
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + 1
			c := a + stride
			d := c + 1
			sub.indices = append(sub.indices, a, c, b, b, c, d)
		}
	}
}

func mgngAddSweepTube(sub *mgngSubmesh, pts []math3d.Vec3, radii []float64, segs int, capEnds bool) {
	if len(pts) < 2 || len(pts) != len(radii) || segs < 3 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		c0 := capEnds && i == 0
		c1 := capEnds && i == len(pts)-2
		mgngAddCylinder(sub, pts[i], pts[i+1], radii[i], radii[i+1], segs, c0, c1)
		if i > 0 {
			r := radii[i]
			mgngAddSphere(sub, pts[i], r, r, r, 6, segs)
		}
	}
}

func mgngParseHexLinear(hex string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float64{0.5, 0.5, 0.5}
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{0.5, 0.5, 0.5}
	}
	return [3]float64{
		mgngSRGBToLinear(float64(r) / 255.0),
		mgngSRGBToLinear(float64(g) / 255.0),
		mgngSRGBToLinear(float64(b) / 255.0),
	}
}

func mgngSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mgngCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}
