package meshha

import (
	"errors"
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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

// mwhmCommand builds the medieval, dwarven, nordic, colossal, paladin and stand styles of kiln gen mesh hammer, the models kiln gen mesh warhammer made before it was merged into hammer.
var mwhmCommand = &clikit.Command{
	Name:   "meshhammer",
	Define: mwhmDefine,
}

const (
	mwhmDefaultPreset = "medieval"
	mwhmDefaultFinish = "steel"
	mwhmDefaultScale  = 1.0
	mwhmDefaultSeed   = int64(1)

	mwhmMinScale  = 0.1
	mwhmMaxScale  = 10.0
	mwhmMinLength = 0.3
	mwhmMaxLength = 3.0
)

type mwhmOptions struct {
	Preset string
	Scale  float64
	Spikes bool
	Runes  bool
	Length float64
	Finish string
	Seed   int64
}

type mwhmReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"style"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Length    float64    `json:"length"`
	Spikes    bool       `json:"spikes"`
	Runes     bool       `json:"runes"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwhmResult struct {
	clikit.Result
	mwhmReport
}

func mwhmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		spikes  bool
		runes   bool
		length  float64
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwhmDefaultPreset, "warhammer `style`: medieval, dwarven, nordic, colossal, paladin, or stand")
	fs.Float64Var(&scale, "scale", mwhmDefaultScale, "uniform scale `multiplier` in [0.1, 10.0]")
	fs.BoolVar(&spikes, "spikes", true, "include crown, beak, and striking-face spikes")
	fs.BoolVar(&runes, "runes", true, "include metallic and emissive rune inlays")
	fs.Float64Var(&length, "length", 0, "haft `length` in meters (0 = style default; otherwise in [0.3, 3.0])")
	fs.StringVar(&finish, "finish", mwhmDefaultFinish, "metal `finish`: steel, darkiron, dwarven, gilded, or obsidian")
	fs.Int64Var(&seed, "seed", mwhmDefaultSeed, "deterministic PRNG `seed` for forging and rune variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hammer takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hammer needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mwhmValidPreset(preset) {
			return clikit.Usagef("-style must be medieval, dwarven, nordic, colossal, paladin, or stand, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !mwhmValidFinish(finish) {
			return clikit.Usagef("-finish must be steel, darkiron, dwarven, gilded, or obsidian, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mwhmMinScale || scale > mwhmMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.1f, %.1f], got %v", mwhmMinScale, mwhmMaxScale, scale)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if length > 0 && (length < mwhmMinLength || length > mwhmMaxLength) {
			return clikit.Usagef("-length must be 0 or in [%.1f, %.1f], got %v", mwhmMinLength, mwhmMaxLength, length)
		}

		opts := mwhmOptions{
			Preset: preset,
			Scale:  scale,
			Spikes: spikes,
			Runes:  runes,
			Length: length,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mwhmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwhmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshhammer"},
			mwhmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, finish=%s, length=%.2fm, scale=%.2g, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Length, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwhmValidPreset(p string) bool {
	switch p {
	case "medieval", "dwarven", "nordic", "colossal", "paladin", "stand":
		return true
	default:
		return false
	}
}

func mwhmValidFinish(f string) bool {
	switch f {
	case "steel", "darkiron", "dwarven", "gilded", "obsidian":
		return true
	default:
		return false
	}
}

func mwhmDefaultLengthForPreset(preset string) float64 {
	switch preset {
	case "medieval":
		return 1.05
	case "dwarven":
		return 1.25
	case "nordic":
		return 0.58
	case "colossal":
		return 1.85
	case "paladin":
		return 1.30
	case "stand":
		return 1.25
	default:
		return 1.05
	}
}

type mwhmPalette struct {
	head     scenemodel.Material
	trim     scenemodel.Material
	iron     scenemodel.Material
	haft     scenemodel.Material
	grip     scenemodel.Material
	runeMat  scenemodel.Material
	standMat scenemodel.Material
}

func mwhmBuildPalette(preset, finish string) mwhmPalette {
	var headCol math3d.Vec4
	var headRough, headMetal float32
	var trimCol math3d.Vec4
	var trimRough, trimMetal float32
	var ironCol math3d.Vec4
	var ironRough, ironMetal float32

	switch finish {
	case "darkiron":
		headCol = math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.29, W: 1}
		headRough, headMetal = 0.42, 0.86
		trimCol = math3d.Vec4{X: 0.62, Y: 0.45, Z: 0.22, W: 1}
		trimRough, trimMetal = 0.36, 0.88
		ironCol = math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1}
		ironRough, ironMetal = 0.48, 0.84
	case "dwarven":
		headCol = math3d.Vec4{X: 0.49, Y: 0.52, Z: 0.54, W: 1}
		headRough, headMetal = 0.28, 0.92
		trimCol = math3d.Vec4{X: 0.84, Y: 0.63, Z: 0.23, W: 1}
		trimRough, trimMetal = 0.24, 0.94
		ironCol = math3d.Vec4{X: 0.30, Y: 0.32, Z: 0.34, W: 1}
		ironRough, ironMetal = 0.38, 0.88
	case "gilded":
		headCol = math3d.Vec4{X: 0.74, Y: 0.77, Z: 0.81, W: 1}
		headRough, headMetal = 0.20, 0.95
		trimCol = math3d.Vec4{X: 0.94, Y: 0.76, Z: 0.28, W: 1}
		trimRough, trimMetal = 0.18, 0.97
		ironCol = math3d.Vec4{X: 0.48, Y: 0.50, Z: 0.54, W: 1}
		ironRough, ironMetal = 0.30, 0.90
	case "obsidian":
		headCol = math3d.Vec4{X: 0.11, Y: 0.10, Z: 0.14, W: 1}
		headRough, headMetal = 0.16, 0.72
		trimCol = math3d.Vec4{X: 0.68, Y: 0.34, Z: 0.22, W: 1}
		trimRough, trimMetal = 0.28, 0.90
		ironCol = math3d.Vec4{X: 0.15, Y: 0.14, Z: 0.18, W: 1}
		ironRough, ironMetal = 0.34, 0.82
	default: // steel
		headCol = math3d.Vec4{X: 0.60, Y: 0.64, Z: 0.68, W: 1}
		headRough, headMetal = 0.28, 0.91
		trimCol = math3d.Vec4{X: 0.78, Y: 0.58, Z: 0.24, W: 1}
		trimRough, trimMetal = 0.28, 0.92
		ironCol = math3d.Vec4{X: 0.28, Y: 0.30, Z: 0.33, W: 1}
		ironRough, ironMetal = 0.40, 0.86
	}

	// Preset-specific material accents while respecting finish.
	haftMat := scenemodel.Material{
		Name:      "warhammer_haft",
		BaseColor: math3d.Vec4{X: 0.34, Y: 0.21, Z: 0.12, W: 1},
		Roughness: 0.64,
		Metallic:  0.04,
	}
	if preset == "colossal" {
		// Reinforced forged steel haft for siege maul.
		haftMat = scenemodel.Material{
			Name:      "warhammer_haft",
			BaseColor: math3d.Vec4{X: 0.32, Y: 0.34, Z: 0.37, W: 1},
			Roughness: 0.38,
			Metallic:  0.88,
		}
	} else if preset == "paladin" {
		// Pale ivory-ash cathedral haft.
		haftMat = scenemodel.Material{
			Name:      "warhammer_haft",
			BaseColor: math3d.Vec4{X: 0.48, Y: 0.36, Z: 0.24, W: 1},
			Roughness: 0.50,
			Metallic:  0.08,
		}
	}

	gripMat := scenemodel.Material{
		Name:      "warhammer_grip",
		BaseColor: math3d.Vec4{X: 0.20, Y: 0.13, Z: 0.09, W: 1},
		Roughness: 0.78,
		Metallic:  0.02,
	}
	if preset == "paladin" {
		gripMat.BaseColor = math3d.Vec4{X: 0.14, Y: 0.20, Z: 0.34, W: 1}
	} else if preset == "nordic" {
		gripMat.BaseColor = math3d.Vec4{X: 0.28, Y: 0.18, Z: 0.11, W: 1}
	}

	// Emissive rune material tuned by style and finish.
	runeBase := math3d.Vec4{X: 0.92, Y: 0.66, Z: 0.20, W: 1}
	runeEmit := math3d.Vec3{X: 1.50, Y: 0.92, Z: 0.20}
	switch {
	case preset == "paladin":
		runeBase = math3d.Vec4{X: 0.18, Y: 0.58, Z: 1.0, W: 1}
		runeEmit = math3d.Vec3{X: 0.35, Y: 1.15, Z: 2.20}
	case preset == "nordic":
		runeBase = math3d.Vec4{X: 0.34, Y: 0.82, Z: 1.0, W: 1}
		runeEmit = math3d.Vec3{X: 0.50, Y: 1.45, Z: 2.10}
	case finish == "obsidian":
		runeBase = math3d.Vec4{X: 0.82, Y: 0.28, Z: 0.95, W: 1}
		runeEmit = math3d.Vec3{X: 1.55, Y: 0.40, Z: 1.90}
	}

	return mwhmPalette{
		head: scenemodel.Material{
			Name:      "warhammer_head",
			BaseColor: headCol,
			Roughness: headRough,
			Metallic:  headMetal,
		},
		trim: scenemodel.Material{
			Name:      "warhammer_trim",
			BaseColor: trimCol,
			Roughness: trimRough,
			Metallic:  trimMetal,
		},
		iron: scenemodel.Material{
			Name:      "warhammer_iron",
			BaseColor: ironCol,
			Roughness: ironRough,
			Metallic:  ironMetal,
		},
		haft: haftMat,
		grip: gripMat,
		runeMat: scenemodel.Material{
			Name:      "warhammer_rune",
			BaseColor: runeBase,
			Emissive:  runeEmit,
			Roughness: 0.22,
			Metallic:  0.15,
		},
		standMat: scenemodel.Material{
			Name:      "warhammer_stand",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.43, Z: 0.41, W: 1},
			Roughness: 0.84,
			Metallic:  0.04,
		},
	}
}

type mwhmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mwhmBuilder struct {
	head  *mwhmSubmesh
	trim  *mwhmSubmesh
	iron  *mwhmSubmesh
	haft  *mwhmSubmesh
	grip  *mwhmSubmesh
	runes *mwhmSubmesh
	stand *mwhmSubmesh
	rng   *rand.Rand
}

func mwhmNewBuilder(seed int64) *mwhmBuilder {
	return &mwhmBuilder{
		head:  &mwhmSubmesh{},
		trim:  &mwhmSubmesh{},
		iron:  &mwhmSubmesh{},
		haft:  &mwhmSubmesh{},
		grip:  &mwhmSubmesh{},
		runes: &mwhmSubmesh{},
		stand: &mwhmSubmesh{},
		rng:   rand.New(rand.NewSource(seed*7919 + 104729)),
	}
}

func (b *mwhmBuilder) allSubmeshes() []*mwhmSubmesh {
	return []*mwhmSubmesh{b.head, b.trim, b.iron, b.haft, b.grip, b.runes, b.stand}
}

func mwhmBuild(opts mwhmOptions) (*scenemodel.Built, mwhmReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mwhmDefaultPreset
	}
	if !mwhmValidPreset(preset) {
		return nil, mwhmReport{}, fmt.Errorf("gen mesh hammer: unsupported style %q", opts.Preset)
	}
	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mwhmDefaultFinish
	}
	if !mwhmValidFinish(finish) {
		return nil, mwhmReport{}, fmt.Errorf("gen mesh hammer: unsupported finish %q", opts.Finish)
	}
	scale := opts.Scale
	if scale == 0 {
		scale = mwhmDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mwhmMinScale || scale > mwhmMaxScale {
		return nil, mwhmReport{}, fmt.Errorf("gen mesh hammer: scale must be in [%.1f, %.1f], got %v", mwhmMinScale, mwhmMaxScale, opts.Scale)
	}
	length := opts.Length
	if length == 0 {
		length = mwhmDefaultLengthForPreset(preset)
	}
	if math.IsNaN(length) || math.IsInf(length, 0) || length < mwhmMinLength || length > mwhmMaxLength {
		return nil, mwhmReport{}, fmt.Errorf("gen mesh hammer: length must be in [%.1f, %.1f], got %v", mwhmMinLength, mwhmMaxLength, opts.Length)
	}

	b := mwhmNewBuilder(opts.Seed)

	switch preset {
	case "medieval":
		mwhmBuildMedieval(b, length, opts.Spikes, opts.Runes)
	case "dwarven":
		mwhmBuildDwarven(b, length, opts.Spikes, opts.Runes, 0)
	case "nordic":
		mwhmBuildNordic(b, length, opts.Spikes, opts.Runes)
	case "colossal":
		mwhmBuildColossal(b, length, opts.Spikes, opts.Runes)
	case "paladin":
		mwhmBuildPaladin(b, length, opts.Spikes, opts.Runes)
	case "stand":
		mwhmBuildStand(b, length, opts.Spikes, opts.Runes)
	}

	// Apply uniform scale and ground cleanly onto y = 0.
	b.scaleAndGround(scale)

	pal := mwhmBuildPalette(preset, finish)
	entries := []struct {
		sub *mwhmSubmesh
		mat scenemodel.Material
	}{
		{b.head, pal.head},
		{b.trim, pal.trim},
		{b.iron, pal.iron},
		{b.haft, pal.haft},
		{b.grip, pal.grip},
		{b.runes, pal.runeMat},
		{b.stand, pal.standMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("warhammer")
	if err := root.AddChild(node); err != nil {
		return nil, mwhmReport{}, fmt.Errorf("gen mesh hammer: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"warhammer": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "warhammer",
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

	rep := mwhmReport{
		Preset:    preset,
		Finish:    finish,
		Scale:     scale,
		Length:    length,
		Spikes:    opts.Spikes,
		Runes:     opts.Runes,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mwhmCleanVec3(bMin),
		BoundsMax: mwhmCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwhmWriteGLB(outPath string, opts mwhmOptions) (mwhmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwhmReport{}, errors.New("gen mesh hammer: output path is required")
	}
	built, rep, err := mwhmBuild(opts)
	if err != nil {
		return mwhmReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwhmReport{}, fmt.Errorf("gen mesh hammer: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwhmReport{}, fmt.Errorf("gen mesh hammer: mkdir: %w", err)
	}
	if err := mwhmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwhmReport{}, fmt.Errorf("gen mesh hammer: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func (b *mwhmBuilder) scaleAndGround(scale float64) {
	minY := math.Inf(1)
	for _, s := range b.allSubmeshes() {
		for i := range s.positions {
			s.positions[i].X *= float32(scale)
			s.positions[i].Y *= float32(scale)
			s.positions[i].Z *= float32(scale)
			if float64(s.positions[i].Y) < minY {
				minY = float64(s.positions[i].Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return
	}
	shift := float32(-minY)
	for _, s := range b.allSubmeshes() {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

// ---------------------------------------------------------------------------
// Preset builders
// ---------------------------------------------------------------------------

// mwhmBuildMedieval constructs a 15th-century knight's bec-de-corbin warhammer:
// octagonal hardwood haft, 4 riveted iron langet straps, central socket block,
// 4-prong toothed hammer face on +X, curved armor-piercing rear beak on -X,
// fluted top thrusting spike, stitched leather grip, and spiked pommel cap.
func mwhmBuildMedieval(b *mwhmBuilder, length float64, spikes, runes bool) {
	jitter := 1.0 + (b.rng.Float64()-0.5)*0.06
	haftR := 0.0175 * math.Sqrt(length/1.05)
	headY := length * 0.86

	// Octagonal hardwood haft.
	b.haft.addTaperedPrismY(0.055, length*0.92, haftR*0.92, haftR*1.02, 8, math.Pi/8)

	// Stitched leather lower grip wrap with spiral-ribbed rings.
	gripBot := 0.07
	gripTop := math.Min(length*0.36, 0.38)
	b.grip.addTaperedPrismY(gripBot, gripTop, haftR*1.12, haftR*1.10, 12, 0)
	rings := 9
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		y := gripBot + t*(gripTop-gripBot)
		b.grip.addTorusY(0, y, 0, haftR*1.12, haftR*0.14, 14, 6)
	}
	// Grip ferrules.
	b.iron.addTaperedPrismY(gripBot-0.014, gripBot+0.004, haftR*1.20, haftR*1.22, 10, 0)
	b.iron.addTaperedPrismY(gripTop-0.004, gripTop+0.018, haftR*1.22, haftR*1.16, 10, 0)

	// Pommel cap with optional bottom stud.
	b.iron.addTaperedPrismY(0.015, 0.058, haftR*1.38, haftR*1.08, 8, math.Pi/8)
	b.trim.addTorusY(0, 0.055, 0, haftR*1.16, haftR*0.15, 12, 6)
	if spikes {
		b.head.addTaperedPrismY(0.0, 0.018, 0.002, haftR*0.55, 4, math.Pi/4)
	}

	// Four riveted iron langet straps extending down from the head socket.
	langetLen := math.Min(length*0.28, 0.30)
	langetTop := headY - 0.018
	langetBot := langetTop - langetLen
	for _, ang := range []float64{0, math.Pi / 2, math.Pi, 3 * math.Pi / 2} {
		cx := math.Cos(ang) * (haftR * 1.06)
		cz := math.Sin(ang) * (haftR * 1.06)
		sx, sz := 0.0045, 0.012
		if math.Abs(math.Sin(ang)) > 0.5 {
			sx, sz = 0.012, 0.0045
		}
		b.iron.addBox(cx, (langetTop+langetBot)*0.5, cz, sx, langetLen, sz)
		// Rivet domes along each langet.
		for r := 0; r < 4; r++ {
			ry := langetBot + 0.025 + float64(r)*(langetLen-0.05)/3.0
			rx := math.Cos(ang) * (haftR*1.06 + 0.003)
			rz := math.Sin(ang) * (haftR*1.06 + 0.003)
			b.iron.addSphere(rx, ry, rz, 0.0035, 4, 6)
		}
	}

	// Central forged steel head socket block with beveled cheeks.
	sockH := 0.068 * jitter
	sockW := 0.056
	sockD := 0.052
	b.head.addBeveledBlock(0, headY, 0, sockW, sockH, sockD, 0.007)
	// Decorative brass/bronze collar trim rings above and below socket.
	b.trim.addBeveledBlock(0, headY-sockH*0.5-0.006, 0, sockW*0.86, 0.012, sockD*0.86, 0.003)
	b.trim.addBeveledBlock(0, headY+sockH*0.5+0.005, 0, sockW*0.80, 0.010, sockD*0.80, 0.003)

	// Hammer neck & striking block on +X.
	neckLen := 0.048 * jitter
	b.head.addTaperedPrismX(sockW*0.45, sockW*0.45+neckLen, headY, 0, 0.022, 0.017, 8)
	faceBaseX := sockW*0.45 + neckLen
	faceW := 0.036
	faceH := 0.048 * jitter
	faceD := 0.048 * jitter
	b.head.addBeveledBlock(faceBaseX+faceW*0.5, headY, 0, faceW, faceH, faceD, 0.006)
	b.trim.addBox(faceBaseX+0.006, headY, 0, 0.008, faceH*1.04, faceD*1.04)

	// 4-prong toothed hammer face on +X.
	prongX0 := faceBaseX + faceW - 0.002
	prongLen := 0.022
	if !spikes {
		prongLen = 0.010
	}
	for _, dy := range []float64{-0.013, 0.013} {
		for _, dz := range []float64{-0.013, 0.013} {
			b.head.addTaperedPrismX(prongX0, prongX0+prongLen, headY+dy, dz, 0.0095, 0.0022, 4)
		}
	}

	// Curved armor-piercing rear beak (bec-de-corbin) on -X.
	beakSegs := 6
	beakTotalLen := 0.145 * jitter
	if !spikes {
		beakTotalLen = 0.085 * jitter
	}
	prevP := math3d.Vec3{X: float32(-sockW * 0.44), Y: float32(headY + 0.004), Z: 0}
	prevR := 0.021
	for i := 1; i <= beakSegs; i++ {
		t := float64(i) / float64(beakSegs)
		x := -sockW*0.44 - t*beakTotalLen
		y := headY + 0.004 - 0.052*t*t
		curP := math3d.Vec3{X: float32(x), Y: float32(y), Z: 0}
		curR := 0.021*(1.0-0.88*t) + 0.0022
		b.head.addLoftedSegment(prevP, curP, prevR, curR, 4, math.Pi/4)
		prevP = curP
		prevR = curR
	}

	// Top thrusting spike (square-section armor piercer).
	if spikes {
		spikeBaseY := headY + sockH*0.5 + 0.010
		spikeLen := 0.135 * jitter
		b.head.addTaperedPrismY(spikeBaseY, spikeBaseY+spikeLen*0.35, 0.015, 0.010, 4, math.Pi/4)
		b.head.addTaperedPrismY(spikeBaseY+spikeLen*0.35, spikeBaseY+spikeLen, 0.010, 0.0018, 4, math.Pi/4)
	} else {
		b.head.addTaperedPrismY(headY+sockH*0.5+0.010, headY+sockH*0.5+0.032, 0.018, 0.009, 8, math.Pi/8)
	}

	// Optional rune inlays on the socket cheeks.
	if runes {
		for _, side := range []float64{-1, 1} {
			z := side * (sockD*0.5 + 0.0015)
			mwhmAddRuneGlyph(b.runes, b.trim, 0, headY, z, side, 0.020, b.rng.Intn(3))
		}
	}
}

// mwhmBuildDwarven constructs a massive angular beveled double-headed dwarven
// warhammer with geometric gold/bronze rune trim, flanged collar, and banded grip.
// yOffset allows mounting inside the weapon stand style.
func mwhmBuildDwarven(b *mwhmBuilder, length float64, spikes, runes bool, yOffset float64) {
	jitter := 1.0 + (b.rng.Float64()-0.5)*0.05
	haftR := 0.022 * math.Sqrt(length/1.25)
	headY := yOffset + length*0.80

	// Stout octagonal haft with twin iron reinforcement bands.
	b.haft.addTaperedPrismY(yOffset+0.08, yOffset+length*0.92, haftR*0.95, haftR*1.08, 8, math.Pi/8)
	for _, frac := range []float64{0.46, 0.58} {
		by := yOffset + length*frac
		b.iron.addTaperedPrismY(by-0.018, by+0.018, haftR*1.16, haftR*1.16, 8, math.Pi/8)
		b.trim.addTorusY(0, by, 0, haftR*1.18, haftR*0.14, 12, 6)
	}

	// Banded leather grip.
	gripBot := yOffset + 0.10
	gripTop := yOffset + math.Min(length*0.38, 0.48)
	b.grip.addTaperedPrismY(gripBot, gripTop, haftR*1.12, haftR*1.12, 10, 0)
	for i := 0; i < 6; i++ {
		t := float64(i) / 5.0
		y := gripBot + t*(gripTop-gripBot)
		b.trim.addTaperedPrismY(y-0.007, y+0.007, haftR*1.20, haftR*1.20, 8, math.Pi/8)
	}

	// Heavy angular dwarven hexagonal pommel.
	b.iron.addTaperedPrismY(yOffset+0.025, yOffset+0.095, haftR*1.65, haftR*1.15, 6, 0)
	b.trim.addTaperedPrismY(yOffset+0.048, yOffset+0.072, haftR*1.72, haftR*1.72, 6, 0)
	if spikes {
		b.head.addTaperedPrismY(yOffset+0.0, yOffset+0.028, 0.003, haftR*0.75, 6, 0)
	}

	// Heavy central socket core & stepped collars.
	coreW := 0.105
	coreH := 0.145 * jitter
	coreD := 0.118 * jitter
	b.head.addBeveledBlock(0, headY, 0, coreW, coreH, coreD, 0.016)
	b.trim.addBeveledBlock(0, headY-coreH*0.5-0.014, 0, coreW*0.82, 0.028, coreD*0.82, 0.006)
	b.trim.addBeveledBlock(0, headY+coreH*0.5+0.012, 0, coreW*0.78, 0.024, coreD*0.78, 0.006)

	// Twin symmetrical beveled striking heads on +X and -X.
	for _, dir := range []float64{-1, 1} {
		neckX0 := dir * (coreW * 0.45)
		neckX1 := dir * (coreW*0.45 + 0.042)
		b.iron.addTaperedPrismX(neckX0, neckX1, headY, 0, 0.056, 0.068, 8)

		blockW := 0.088 * jitter
		blockH := 0.175 * jitter
		blockD := 0.142 * jitter
		bx := neckX1 + dir*(blockW*0.5-0.004)
		b.head.addBeveledBlock(bx, headY, 0, blockW, blockH, blockD, 0.018)

		// Geometric stepped gold/bronze trim frames on outer perimeter.
		b.trim.addBeveledBlock(neckX1+dir*0.014, headY, 0, 0.018, blockH*1.04, blockD*1.04, 0.006)
		b.trim.addBeveledBlock(bx+dir*(blockW*0.32), headY, 0, 0.014, blockH*0.92, blockD*0.92, 0.005)

		// Striking face center boss & corner studs/spikes.
		faceX := bx + dir*(blockW*0.5)
		b.head.addBeveledBlock(faceX+dir*0.010, headY, 0, 0.020, blockH*0.64, blockD*0.64, 0.006)
		if spikes {
			for _, dy := range []float64{-0.048, 0.048} {
				for _, dz := range []float64{-0.036, 0.036} {
					b.head.addTaperedPrismX(faceX+dir*0.016, faceX+dir*0.042, headY+dy, dz, 0.012, 0.0025, 4)
				}
			}
		}

		// Geometric cheek rune panels on +Z and -Z.
		if runes {
			for _, side := range []float64{-1, 1} {
				z := side * (blockD*0.5 + 0.002)
				mwhmAddRuneGlyph(b.runes, b.trim, bx, headY, z, side, 0.040, (b.rng.Intn(3)+1)%3)
			}
		}
	}

	// Dwarven crown crest / top spike.
	crownY := headY + coreH*0.5 + 0.024
	if spikes {
		b.head.addTaperedPrismY(crownY, crownY+0.095*jitter, 0.032, 0.004, 4, math.Pi/4)
		b.trim.addBeveledBlock(0, crownY+0.012, 0, 0.056, 0.020, 0.056, 0.005)
	} else {
		b.trim.addBeveledBlock(0, crownY+0.014, 0, 0.064, 0.028, 0.064, 0.007)
	}

	// Central socket rune medallion.
	if runes {
		for _, side := range []float64{-1, 1} {
			z := side * (coreD*0.5 + 0.002)
			mwhmAddRuneGlyph(b.runes, b.trim, 0, headY, z, side, 0.036, 0)
		}
	}
}

// mwhmBuildNordic constructs a compact mythologic Nordic short-handled thunder
// hammer with beveled trapezoid iron block, braided leather grip, and pommel ring.
func mwhmBuildNordic(b *mwhmBuilder, length float64, spikes, runes bool) {
	jitter := 1.0 + (b.rng.Float64()-0.5)*0.05
	haftR := 0.021 * math.Sqrt(length/0.58)
	headY := length * 0.78

	// Short stout hardwood haft passing cleanly through the hammer head.
	b.haft.addTaperedPrismY(0.08, headY+0.088, haftR*0.92, haftR*1.04, 10, 0)

	// Braided / spiral-ribbed leather grip wrap.
	gripBot := 0.09
	gripTop := headY - 0.085
	if gripTop > gripBot+0.05 {
		b.grip.addTaperedPrismY(gripBot, gripTop, haftR*1.12, haftR*1.10, 12, 0)
		wraps := 11
		for i := 0; i < wraps; i++ {
			t := (float64(i) + 0.5) / float64(wraps)
			y := gripBot + t*(gripTop-gripBot)
			b.grip.addTorusY(0, y, 0, haftR*1.13, haftR*0.16, 14, 6)
		}
		b.iron.addTaperedPrismY(gripBot-0.012, gripBot+0.006, haftR*1.24, haftR*1.24, 10, 0)
		b.iron.addTaperedPrismY(gripTop-0.006, gripTop+0.014, haftR*1.24, haftR*1.24, 10, 0)
	}

	// Forged pommel cap and hanging pommel ring at the bottom.
	b.iron.addTaperedPrismY(0.048, 0.092, haftR*1.38, haftR*1.15, 8, math.Pi/8)
	b.trim.addTorusY(0, 0.086, 0, haftR*1.22, haftR*0.14, 14, 6)
	// Pommel ring in XY plane.
	b.iron.addTorusZ(0, 0.028, 0, 0.026, 0.0065, 18, 8)

	// Iconic beveled trapezoid Nordic iron block head (wider at top, tapered underside).
	headW := 0.235 * jitter
	headH := 0.132 * jitter
	headD := 0.130 * jitter
	mwhmAddTrapezoidHead(b.head, 0, headY, 0, headW, headH, headD, 0.022)

	// Knotwork/geometric metallic trim bands around the waist and end caps.
	b.trim.addBeveledBlock(0, headY, 0, 0.036, headH*1.03, headD*1.03, 0.008)
	for _, dir := range []float64{-1, 1} {
		ex := dir * (headW*0.5 - 0.018)
		b.trim.addBeveledBlock(ex, headY, 0, 0.016, headH*0.92, headD*0.92, 0.006)
		if spikes {
			b.head.addTaperedPrismX(dir*(headW*0.5-0.004), dir*(headW*0.5+0.024), headY, 0, 0.024, 0.004, 4)
		}
	}

	// Proud top haft cap boss.
	topY := headY + headH*0.5
	b.iron.addTaperedPrismY(topY-0.004, topY+0.026, haftR*1.32, haftR*0.95, 8, math.Pi/8)
	if spikes {
		b.head.addTaperedPrismY(topY+0.024, topY+0.062, haftR*0.85, 0.003, 4, math.Pi/4)
	}

	// Norse rune inlays on both broad cheeks.
	if runes {
		for _, side := range []float64{-1, 1} {
			z := side * (headD*0.5 + 0.002)
			mwhmAddRuneGlyph(b.runes, b.trim, -0.055, headY, z, side, 0.032, 1)
			mwhmAddRuneGlyph(b.runes, b.trim, 0.055, headY, z, side, 0.032, 2)
		}
	}
}

// mwhmBuildColossal constructs a two-handed titan siege warhammer with oversized
// riveted iron cylinder/anvil head and reinforced steel haft.
func mwhmBuildColossal(b *mwhmBuilder, length float64, spikes, runes bool) {
	jitter := 1.0 + (b.rng.Float64()-0.5)*0.05
	haftR := 0.028 * math.Sqrt(length/1.85)
	headY := length * 0.82

	// Heavy reinforced steel haft with structural collars.
	b.haft.addTaperedPrismY(0.11, length*0.93, haftR*0.96, haftR*1.12, 12, 0)
	for _, frac := range []float64{0.42, 0.56, 0.68} {
		y := length * frac
		b.iron.addTaperedPrismY(y-0.022, y+0.022, haftR*1.28, haftR*1.28, 10, 0)
		b.trim.addTorusY(0, y, 0, haftR*1.30, haftR*0.14, 14, 6)
	}

	// Dual two-handed leather grip zones.
	for _, seg := range [][2]float64{{0.14, length * 0.34}, {length * 0.45, length * 0.53}} {
		if seg[1] > seg[0]+0.05 {
			b.grip.addTaperedPrismY(seg[0], seg[1], haftR*1.15, haftR*1.15, 12, 0)
			for k := 0; k <= 4; k++ {
				y := seg[0] + float64(k)/4.0*(seg[1]-seg[0])
				b.iron.addTorusY(0, y, 0, haftR*1.17, haftR*0.11, 14, 6)
			}
		}
	}

	// Massive counterweight pommel.
	b.iron.addTaperedPrismY(0.035, 0.115, haftR*1.85, haftR*1.25, 8, math.Pi/8)
	b.trim.addBeveledBlock(0, 0.075, 0, haftR*3.4, 0.024, haftR*3.4, 0.006)
	if spikes {
		b.head.addTaperedPrismY(0.0, 0.038, 0.004, haftR*0.95, 4, math.Pi/4)
	}

	// Oversized cylindrical/octagonal siege drum head along X.
	drumLen := 0.44 * jitter
	drumR := 0.135 * jitter
	b.head.addTaperedPrismX(-drumLen*0.5, drumLen*0.5, headY, 0, drumR, drumR, 12)

	// Heavy iron reinforcing hoops and dome rivets around the drum.
	for _, xFrac := range []float64{-0.40, -0.18, 0.18, 0.40} {
		hx := drumLen * xFrac
		b.iron.addTaperedPrismX(hx-0.018, hx+0.018, headY, 0, drumR*1.07, drumR*1.07, 12)
		for r := 0; r < 8; r++ {
			ang := float64(r) * (2 * math.Pi / 8)
			ry := headY + math.Cos(ang)*(drumR*1.08)
			rz := math.Sin(ang) * (drumR * 1.08)
			b.trim.addSphere(hx, ry, rz, 0.010, 4, 6)
		}
	}

	// Central anvil saddle & buttress brackets connecting haft to drum.
	b.iron.addBeveledBlock(0, headY, 0, 0.125, drumR*2.18, drumR*2.18, 0.016)
	b.trim.addBeveledBlock(0, headY-drumR*1.12, 0, 0.11, 0.032, 0.11, 0.007)

	// Reinforced anvil striking faces on +X and -X.
	for _, dir := range []float64{-1, 1} {
		fx := dir * (drumLen * 0.5)
		b.iron.addTaperedPrismX(fx, fx+dir*0.034, headY, 0, drumR*0.96, drumR*0.80, 12)
		if spikes {
			// Central siege ram spike + 4 perimeter spikes.
			b.head.addTaperedPrismX(fx+dir*0.030, fx+dir*0.095, headY, 0, 0.032, 0.004, 6)
			for r := 0; r < 4; r++ {
				ang := float64(r)*(math.Pi/2) + math.Pi/4
				sy := headY + math.Cos(ang)*(drumR*0.56)
				sz := math.Sin(ang) * (drumR * 0.56)
				b.head.addTaperedPrismX(fx+dir*0.030, fx+dir*0.068, sy, sz, 0.016, 0.003, 4)
			}
		}
	}

	// Crown spike on top of the siege drum.
	if spikes {
		topY := headY + drumR*1.08
		b.head.addTaperedPrismY(topY, topY+0.125*jitter, 0.042, 0.004, 4, math.Pi/4)
	}

	// Glowing forge-rune core bands on drum cheeks.
	if runes {
		for _, side := range []float64{-1, 1} {
			z := side * (drumR*1.09 + 0.002)
			mwhmAddRuneGlyph(b.runes, b.trim, 0, headY, z, side, 0.052, 0)
		}
	}
}

// mwhmBuildPaladin constructs an ornate gilded cathedral warhammer with winged
// side plates, Gothic finial crown, and glowing sapphire/gold rune core.
func mwhmBuildPaladin(b *mwhmBuilder, length float64, spikes, runes bool) {
	jitter := 1.0 + (b.rng.Float64()-0.5)*0.04
	haftR := 0.020 * math.Sqrt(length/1.30)
	headY := length * 0.80

	// Fluted cathedral haft with gilded collar bands.
	b.haft.addTaperedPrismY(0.09, length*0.92, haftR*0.92, haftR*1.05, 12, 0)
	for _, frac := range []float64{0.44, 0.62} {
		y := length * frac
		b.trim.addTaperedPrismY(y-0.014, y+0.014, haftR*1.26, haftR*1.26, 12, 0)
		b.trim.addTorusY(0, y, 0, haftR*1.30, haftR*0.14, 14, 6)
	}

	// Leather grip with gilded diamond bands.
	gripBot := 0.11
	gripTop := math.Min(length*0.38, 0.48)
	b.grip.addTaperedPrismY(gripBot, gripTop, haftR*1.12, haftR*1.10, 12, 0)
	for i := 0; i <= 5; i++ {
		y := gripBot + float64(i)/5.0*(gripTop-gripBot)
		b.trim.addTorusY(0, y, 0, haftR*1.16, haftR*0.13, 14, 6)
	}

	// Ornate flared cathedral pommel.
	b.trim.addTaperedPrismY(0.032, 0.105, haftR*1.75, haftR*1.10, 8, math.Pi/8)
	b.head.addTaperedPrismY(0.055, 0.085, haftR*1.55, haftR*1.55, 8, math.Pi/8)
	if spikes {
		b.trim.addTaperedPrismY(0.0, 0.034, 0.003, haftR*0.80, 4, math.Pi/4)
	}

	// Central sculpted cathedral head core.
	coreW := 0.255 * jitter
	coreH := 0.148 * jitter
	coreD := 0.118 * jitter
	b.head.addBeveledBlock(0, headY, 0, coreW, coreH, coreD, 0.018)

	// Gilded cathedral collar & end frames.
	b.trim.addBeveledBlock(0, headY-coreH*0.5-0.016, 0, 0.095, 0.032, 0.095, 0.008)
	b.trim.addBeveledBlock(0, headY+coreH*0.5+0.014, 0, 0.088, 0.028, 0.088, 0.008)
	for _, dir := range []float64{-1, 1} {
		fx := dir * (coreW*0.5 - 0.016)
		b.trim.addBeveledBlock(fx, headY, 0, 0.022, coreH*1.04, coreD*1.04, 0.007)
		if spikes {
			b.head.addTaperedPrismX(dir*(coreW*0.5-0.002), dir*(coreW*0.5+0.032), headY, 0, 0.028, 0.004, 4)
		}
	}

	// Ornate gilded winged side plates flaring along +Z/-Z and angled upward.
	for _, side := range []float64{-1, 1} {
		for _, dir := range []float64{-1, 1} {
			for tier := 0; tier < 3; tier++ {
				t := float64(tier)
				wingLen := (0.095 - t*0.016) * jitter
				wingH := 0.026 - t*0.003
				cx := dir * (0.058 + t*0.012)
				cy := headY + 0.036 - t*0.028
				cz := side * (coreD*0.5 + 0.010 + t*0.002)
				angle := dir * (0.28 - t*0.08)
				ux := math3d.Vec3{X: float32(math.Cos(angle)), Y: float32(math.Sin(angle)), Z: 0}
				uy := math3d.Vec3{X: float32(-math.Sin(angle)), Y: float32(math.Cos(angle)), Z: 0}
				uz := math3d.Vec3{X: 0, Y: 0, Z: 1}
				b.trim.addOrientedBox(
					math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)},
					ux, uy, uz,
					wingLen*0.5, wingH*0.5, 0.006,
				)
			}
		}
	}

	// Gothic spire finial crown.
	crownY := headY + coreH*0.5 + 0.028
	if spikes {
		b.trim.addTaperedPrismY(crownY, crownY+0.035, 0.036, 0.022, 6, 0)
		b.head.addTaperedPrismY(crownY+0.032, crownY+0.135*jitter, 0.020, 0.0025, 4, math.Pi/4)
	} else {
		b.trim.addTaperedPrismY(crownY, crownY+0.042, 0.036, 0.014, 8, math.Pi/8)
	}

	// Glowing sapphire/gold cathedral rune core in the center of both cheeks.
	if runes {
		for _, side := range []float64{-1, 1} {
			z := side * (coreD*0.5 + 0.004)
			// Recessed gilded diamond frame + glowing sapphire crystal core.
			b.trim.addOrientedBox(
				math3d.Vec3{X: 0, Y: float32(headY), Z: float32(z)},
				math3d.Vec3{X: 0.7071, Y: 0.7071, Z: 0},
				math3d.Vec3{X: -0.7071, Y: 0.7071, Z: 0},
				math3d.Vec3{X: 0, Y: 0, Z: 1},
				0.034, 0.034, 0.005,
			)
			b.runes.addOrientedBox(
				math3d.Vec3{X: 0, Y: float32(headY), Z: float32(z + side*0.004)},
				math3d.Vec3{X: 0.7071, Y: 0.7071, Z: 0},
				math3d.Vec3{X: -0.7071, Y: 0.7071, Z: 0},
				math3d.Vec3{X: 0, Y: 0, Z: 1},
				0.024, 0.024, 0.006,
			)
			// Horizontal rune bars extending toward the striking faces.
			for _, dir := range []float64{-1, 1} {
				b.runes.addBox(dir*0.078, headY, z+side*0.002, 0.048, 0.010, 0.006)
			}
		}
	}
}

// mwhmBuildStand constructs a carved stone & wood forge-display weapon rack
// holding a dwarven warhammer upright cleanly grounded on y = 0.
func mwhmBuildStand(b *mwhmBuilder, length float64, spikes, runes bool) {
	// Carved stepped stone plinth base.
	b.stand.addBeveledBlock(0, 0.035, 0, 0.56, 0.070, 0.36, 0.012)
	b.stand.addBeveledBlock(0, 0.095, 0, 0.44, 0.055, 0.26, 0.010)

	// Carved stone socket pedestal for the pommel.
	b.stand.addTaperedPrismY(0.115, 0.175, 0.095, 0.072, 8, math.Pi/8)

	// Twin upright timber/iron weapon-rack stanchions flanking the haft along Z.
	stanchionH := math.Min(length*0.58, 0.74)
	for _, side := range []float64{-1, 1} {
		sz := side * 0.095
		b.haft.addBeveledBlock(0, 0.12+stanchionH*0.5, sz, 0.046, stanchionH, 0.036, 0.005)
		// Stone foot collar & iron cap bracket.
		b.stand.addBeveledBlock(0, 0.145, sz, 0.064, 0.052, 0.054, 0.006)
		b.iron.addBeveledBlock(0, 0.12+stanchionH+0.010, sz, 0.054, 0.024, 0.044, 0.004)
	}

	// Horizontal cradle yoke clamping the warhammer haft.
	yokeY := 0.12 + stanchionH*0.86
	b.iron.addBox(0, yokeY, 0, 0.042, 0.034, 0.215)
	b.trim.addTorusY(0, yokeY, 0, 0.042, 0.008, 14, 6)

	// Diagonal buttress struts from plinth to stanchions.
	for _, side := range []float64{-1, 1} {
		p0 := math3d.Vec3{X: 0, Y: 0.12, Z: float32(side * 0.155)}
		p1 := math3d.Vec3{X: 0, Y: float32(0.12 + stanchionH*0.42), Z: float32(side * 0.095)}
		b.haft.addLoftedSegment(p0, p1, 0.018, 0.015, 6, 0)
	}

	// Optional carved rune plaque on the front stone plinth face.
	if runes {
		b.trim.addBeveledBlock(0, 0.095, 0.132, 0.16, 0.038, 0.012, 0.003)
		b.runes.addBox(0, 0.095, 0.139, 0.11, 0.014, 0.006)
	}

	// Dwarven warhammer resting upright inside the pedestal & cradle.
	mwhmBuildDwarven(b, length, spikes, runes, 0.155)
}

// ---------------------------------------------------------------------------
// Geometric primitives & rune glyph helpers
// ---------------------------------------------------------------------------

// mwhmAddRuneGlyph places a geometric Norse/Dwarven rune glyph and trim frame
// on a face parallel to the XY plane at depth z facing side (+1 or -1).
func mwhmAddRuneGlyph(runeSub, trimSub *mwhmSubmesh, cx, cy, z, side, size float64, variant int) {
	t := size * 0.16
	d := 0.005
	// Backing trim frame bars (top & bottom).
	trimSub.addBox(cx, cy+size*0.58, z, size*0.82, t*0.85, d)
	trimSub.addBox(cx, cy-size*0.58, z, size*0.82, t*0.85, d)

	rz := z + side*0.0025
	// Vertical rune stave.
	runeSub.addBox(cx, cy, rz, t, size, d)

	// Angled branches depending on variant (0: diamond/othala, 1: algiz/trident, 2: ansuz/twin chevrons).
	ux1 := math3d.Vec3{X: 0.7071, Y: 0.7071, Z: 0}
	uy1 := math3d.Vec3{X: -0.7071, Y: 0.7071, Z: 0}
	ux2 := math3d.Vec3{X: 0.7071, Y: -0.7071, Z: 0}
	uy2 := math3d.Vec3{X: 0.7071, Y: 0.7071, Z: 0}
	uz := math3d.Vec3{X: 0, Y: 0, Z: 1}

	switch variant % 3 {
	case 0:
		runeSub.addOrientedBox(math3d.Vec3{X: float32(cx + size*0.18), Y: float32(cy + size*0.16), Z: float32(rz)}, ux1, uy1, uz, size*0.24, t*0.48, d*0.5)
		runeSub.addOrientedBox(math3d.Vec3{X: float32(cx - size*0.18), Y: float32(cy + size*0.16), Z: float32(rz)}, ux2, uy2, uz, size*0.24, t*0.48, d*0.5)
		runeSub.addOrientedBox(math3d.Vec3{X: float32(cx + size*0.18), Y: float32(cy - size*0.16), Z: float32(rz)}, ux2, uy2, uz, size*0.24, t*0.48, d*0.5)
		runeSub.addOrientedBox(math3d.Vec3{X: float32(cx - size*0.18), Y: float32(cy - size*0.16), Z: float32(rz)}, ux1, uy1, uz, size*0.24, t*0.48, d*0.5)
	case 1:
		runeSub.addOrientedBox(math3d.Vec3{X: float32(cx + size*0.20), Y: float32(cy + size*0.22), Z: float32(rz)}, ux1, uy1, uz, size*0.28, t*0.48, d*0.5)
		runeSub.addOrientedBox(math3d.Vec3{X: float32(cx - size*0.20), Y: float32(cy + size*0.22), Z: float32(rz)}, ux2, uy2, uz, size*0.28, t*0.48, d*0.5)
	default:
		runeSub.addOrientedBox(math3d.Vec3{X: float32(cx + size*0.20), Y: float32(cy + size*0.22), Z: float32(rz)}, ux2, uy2, uz, size*0.26, t*0.48, d*0.5)
		runeSub.addOrientedBox(math3d.Vec3{X: float32(cx + size*0.20), Y: float32(cy - size*0.04), Z: float32(rz)}, ux2, uy2, uz, size*0.26, t*0.48, d*0.5)
	}
}

// mwhmAddTrapezoidHead builds a beveled Nordic trapezoid hammer block along X
// (wider across the upper face than the lower face, with chamfered ends).
func mwhmAddTrapezoidHead(s *mwhmSubmesh, cx, cy, cz, w, h, d, bevel float64) {
	hw := w * 0.5
	hh := h * 0.5
	hd := d * 0.5
	b := math.Min(bevel, math.Min(hw, math.Min(hh, hd))*0.45)

	// Four X stations: outer-left, inner-left, inner-right, outer-right.
	xs := []float64{cx - hw, cx - hw + b, cx + hw - b, cx + hw}
	// Y/Z scale factors per station for chamfered ends.
	sc := []float64{1.0 - b/hh*0.85, 1.0, 1.0, 1.0 - b/hh*0.85}

	ringAt := func(x, scale float64) [8]math3d.Vec3 {
		topH := hh * scale
		botH := hh * scale
		topD := hd * scale
		botD := hd * scale * 0.80
		ch := b * 0.55 * scale
		return [8]math3d.Vec3{
			{X: float32(x), Y: float32(cy - botH), Z: float32(cz - botD + ch)},
			{X: float32(x), Y: float32(cy - botH), Z: float32(cz + botD - ch)},
			{X: float32(x), Y: float32(cy - botH + ch), Z: float32(cz + botD)},
			{X: float32(x), Y: float32(cy + topH - ch), Z: float32(cz + topD)},
			{X: float32(x), Y: float32(cy + topH), Z: float32(cz + topD - ch)},
			{X: float32(x), Y: float32(cy + topH), Z: float32(cz - topD + ch)},
			{X: float32(x), Y: float32(cy + topH - ch), Z: float32(cz - topD)},
			{X: float32(x), Y: float32(cy - botH + ch), Z: float32(cz - botD)},
		}
	}

	rings := make([][8]math3d.Vec3, len(xs))
	for i := range xs {
		rings[i] = ringAt(xs[i], sc[i])
	}
	for i := 0; i < len(rings)-1; i++ {
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			s.addQuad(rings[i][k], rings[i+1][k], rings[i+1][kn], rings[i][kn])
		}
	}
	// End caps.
	cL := math3d.Vec3{X: float32(xs[0]), Y: float32(cy), Z: float32(cz)}
	cR := math3d.Vec3{X: float32(xs[len(xs)-1]), Y: float32(cy), Z: float32(cz)}
	for k := 0; k < 8; k++ {
		kn := (k + 1) % 8
		s.addTri(cL, rings[0][k], rings[0][kn])
		s.addTri(cR, rings[len(rings)-1][kn], rings[len(rings)-1][k])
	}
}

func (s *mwhmSubmesh) addTri(a, b, c math3d.Vec3) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	n := math3d.Vec3{
		X: ab.Y*ac.Z - ab.Z*ac.Y,
		Y: ab.Z*ac.X - ab.X*ac.Z,
		Z: ab.X*ac.Y - ab.Y*ac.X,
	}
	nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
	if nLen < 1e-10 {
		return
	}
	inv := float32(1.0 / nLen)
	n = math3d.Vec3{X: n.X * inv, Y: n.Y * inv, Z: n.Z * inv}

	base := uint32(len(s.positions))
	s.positions = append(s.positions, a, b, c)
	s.normals = append(s.normals, n, n, n)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mwhmSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	s.addTri(a, b, c)
	s.addTri(a, c, d)
}

func (s *mwhmSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(
		math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		sx*0.5, sy*0.5, sz*0.5,
	)
}

func (s *mwhmSubmesh) addOrientedBox(center, ux, uy, uz math3d.Vec3, hx, hy, hz float64) {
	pt := func(sx, sy, sz float64) math3d.Vec3 {
		return math3d.Vec3{
			X: center.X + ux.X*float32(sx*hx) + uy.X*float32(sy*hy) + uz.X*float32(sz*hz),
			Y: center.Y + ux.Y*float32(sx*hx) + uy.Y*float32(sy*hy) + uz.Y*float32(sz*hz),
			Z: center.Z + ux.Z*float32(sx*hx) + uy.Z*float32(sy*hy) + uz.Z*float32(sz*hz),
		}
	}
	v000 := pt(-1, -1, -1)
	v100 := pt(1, -1, -1)
	v110 := pt(1, 1, -1)
	v010 := pt(-1, 1, -1)
	v001 := pt(-1, -1, 1)
	v101 := pt(1, -1, 1)
	v111 := pt(1, 1, 1)
	v011 := pt(-1, 1, 1)

	s.addQuad(v001, v101, v111, v011) // +Z
	s.addQuad(v100, v000, v010, v110) // -Z
	s.addQuad(v101, v100, v110, v111) // +X
	s.addQuad(v000, v001, v011, v010) // -X
	s.addQuad(v011, v111, v110, v010) // +Y
	s.addQuad(v000, v100, v101, v001) // -Y
}

// addBeveledBlock builds a chamfered 3D block with 45-degree beveled edges on all axes.
func (s *mwhmSubmesh) addBeveledBlock(cx, cy, cz, sx, sy, sz, bevel float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	b := math.Min(bevel, math.Min(hx, math.Min(hy, hz))*0.45)
	if b <= 1e-5 {
		s.addBox(cx, cy, cz, sx, sy, sz)
		return
	}

	xs := []float64{cx - hx, cx - hx + b, cx + hx - b, cx + hx}
	inset := []float64{b, 0, 0, b}

	ringAt := func(x, in float64) [8]math3d.Vec3 {
		ry := hy - in
		rz := hz - in
		ch := b
		if in > 0 {
			ch = b * 0.45
		}
		if ch > ry*0.9 {
			ch = ry * 0.9
		}
		if ch > rz*0.9 {
			ch = rz * 0.9
		}
		return [8]math3d.Vec3{
			{X: float32(x), Y: float32(cy - ry), Z: float32(cz - rz + ch)},
			{X: float32(x), Y: float32(cy - ry), Z: float32(cz + rz - ch)},
			{X: float32(x), Y: float32(cy - ry + ch), Z: float32(cz + rz)},
			{X: float32(x), Y: float32(cy + ry - ch), Z: float32(cz + rz)},
			{X: float32(x), Y: float32(cy + ry), Z: float32(cz + rz - ch)},
			{X: float32(x), Y: float32(cy + ry), Z: float32(cz - rz + ch)},
			{X: float32(x), Y: float32(cy + ry - ch), Z: float32(cz - rz)},
			{X: float32(x), Y: float32(cy - ry + ch), Z: float32(cz - rz)},
		}
	}

	rings := make([][8]math3d.Vec3, 4)
	for i := 0; i < 4; i++ {
		rings[i] = ringAt(xs[i], inset[i])
	}
	for i := 0; i < 3; i++ {
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			s.addQuad(rings[i][k], rings[i+1][k], rings[i+1][kn], rings[i][kn])
		}
	}
	cL := math3d.Vec3{X: float32(xs[0]), Y: float32(cy), Z: float32(cz)}
	cR := math3d.Vec3{X: float32(xs[3]), Y: float32(cy), Z: float32(cz)}
	for k := 0; k < 8; k++ {
		kn := (k + 1) % 8
		s.addTri(cL, rings[0][kn], rings[0][k])
		s.addTri(cR, rings[3][k], rings[3][kn])
	}
}

func (s *mwhmSubmesh) addTaperedPrismY(y0, y1, r0, r1 float64, sides int, phase float64) {
	if y1 < y0 {
		y0, y1 = y1, y0
		r0, r1 = r1, r0
	}
	s.addLoftedSegment(
		math3d.Vec3{X: 0, Y: float32(y0), Z: 0},
		math3d.Vec3{X: 0, Y: float32(y1), Z: 0},
		r0, r1, sides, phase,
	)
}

func (s *mwhmSubmesh) addTaperedPrismX(x0, x1, cy, cz, r0, r1 float64, sides int) {
	if x1 < x0 {
		x0, x1 = x1, x0
		r0, r1 = r1, r0
	}
	s.addLoftedSegment(
		math3d.Vec3{X: float32(x0), Y: float32(cy), Z: float32(cz)},
		math3d.Vec3{X: float32(x1), Y: float32(cy), Z: float32(cz)},
		r0, r1, sides, math.Pi/float64(sides),
	)
}

func (s *mwhmSubmesh) addLoftedSegment(p0, p1 math3d.Vec3, r0, r1 float64, sides int, phase float64) {
	if sides < 3 {
		sides = 3
	}
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	segLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if segLen < 1e-7 {
		return
	}
	ax := math3d.Vec3{X: float32(dx / segLen), Y: float32(dy / segLen), Z: float32(dz / segLen)}
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(ax.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mwhmNorm3(mwhmCross3(ref, ax))
	v := mwhmNorm3(mwhmCross3(ax, u))

	ring0 := make([]math3d.Vec3, sides)
	ring1 := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		ang := phase + float64(i)*(2*math.Pi/float64(sides))
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = math3d.Vec3{
			X: p0.X + float32(r0)*(u.X*float32(ca)+v.X*float32(sa)),
			Y: p0.Y + float32(r0)*(u.Y*float32(ca)+v.Y*float32(sa)),
			Z: p0.Z + float32(r0)*(u.Z*float32(ca)+v.Z*float32(sa)),
		}
		ring1[i] = math3d.Vec3{
			X: p1.X + float32(r1)*(u.X*float32(ca)+v.X*float32(sa)),
			Y: p1.Y + float32(r1)*(u.Y*float32(ca)+v.Y*float32(sa)),
			Z: p1.Z + float32(r1)*(u.Z*float32(ca)+v.Z*float32(sa)),
		}
	}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		s.addQuad(ring0[i], ring0[in], ring1[in], ring1[i])
		s.addTri(p0, ring0[in], ring0[i])
		s.addTri(p1, ring1[i], ring1[in])
	}
}

func (s *mwhmSubmesh) addSphere(cx, cy, cz, r float64, latSegs, lonSegs int) {
	if latSegs < 3 {
		latSegs = 3
	}
	if lonSegs < 4 {
		lonSegs = 4
	}
	pt := func(lat, lon int) math3d.Vec3 {
		theta := float64(lat) * math.Pi / float64(latSegs)
		phi := float64(lon) * 2 * math.Pi / float64(lonSegs)
		st, ct := math.Sin(theta), math.Cos(theta)
		return math3d.Vec3{
			X: float32(cx + r*st*math.Cos(phi)),
			Y: float32(cy + r*ct),
			Z: float32(cz + r*st*math.Sin(phi)),
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			a := pt(lat, lon)
			b := pt(lat+1, lon)
			c := pt(lat+1, lon+1)
			d := pt(lat, lon+1)
			if lat > 0 {
				s.addTri(a, d, b)
			}
			if lat < latSegs-1 {
				s.addTri(b, d, c)
			}
		}
	}
}

func (s *mwhmSubmesh) addTorusY(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	s.addTorus(cx, cy, cz, majorR, minorR, majorSegs, minorSegs, false)
}

func (s *mwhmSubmesh) addTorusZ(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	s.addTorus(cx, cy, cz, majorR, minorR, majorSegs, minorSegs, true)
}

func (s *mwhmSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, xyPlane bool) {
	pt := func(i, j int) math3d.Vec3 {
		u := float64(i%majorSegs) * 2 * math.Pi / float64(majorSegs)
		v := float64(j%minorSegs) * 2 * math.Pi / float64(minorSegs)
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		rr := majorR + minorR*cv
		if xyPlane {
			return math3d.Vec3{
				X: float32(cx + rr*cu),
				Y: float32(cy + rr*su),
				Z: float32(cz + minorR*sv),
			}
		}
		return math3d.Vec3{
			X: float32(cx + rr*cu),
			Y: float32(cy + minorR*sv),
			Z: float32(cz + rr*su),
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := pt(i, j)
			b := pt(i+1, j)
			c := pt(i+1, j+1)
			d := pt(i, j+1)
			s.addQuad(a, b, c, d)
		}
	}
}

func mwhmCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mwhmNorm3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-10 {
		return math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mwhmCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mwhmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhammer-*.tmp")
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
