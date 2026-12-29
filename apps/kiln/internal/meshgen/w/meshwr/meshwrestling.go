package meshwr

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshwrestlingCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshwrestling",
	Summary: "Generate procedural pro-wrestling ring, steel cage, lucha hex ring, entrance ramp, Olympic mat, televised pro ring, boxing ring, and lucha libre ring GLBs",
	Define:  mwrsDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"broadcast-pro", "pro"}, {"boxing", "boxing"}, {"lucha", "lucha"}},
	Command: mwstrCommand,
})

type mwrsReport struct {
	Output     string     `json:"output"`
	Preset     string     `json:"preset"`
	Size       float64    `json:"size"`
	DeckHeight float64    `json:"deck_height"`
	Ropes      int        `json:"ropes"`
	Steps      bool       `json:"steps"`
	Table      bool       `json:"table"`
	Chairs     int        `json:"chairs"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"bounds_min"`
	BoundsMax  [3]float64 `json:"bounds_max"`
}

type mwrsResult struct {
	clikit.Result
	mwrsReport
}

type mwrsOptions struct {
	Preset         string
	Size           float64
	DeckHeight     float64
	Ropes          int
	Steps          bool
	Table          bool
	Chairs         int
	ChairsExplicit bool
	Seed           int64
}

const (
	mwrsDefaultPreset     = "pro"
	mwrsDefaultSize       = 6.0
	mwrsDefaultDeckHeight = 1.0
	mwrsDefaultRopes      = 3
	mwrsDefaultSeed       = int64(1)
)

type mwrsSlot int

const (
	mwrsSlotCanvas mwrsSlot = iota
	mwrsSlotApron
	mwrsSlotPost
	mwrsSlotRopeRed
	mwrsSlotRopeWhite
	mwrsSlotRopeBlue
	mwrsSlotTurnbuckle
	mwrsSlotSteps
	mwrsSlotCage
	mwrsSlotLED
	mwrsSlotTable
	mwrsSlotCount
)

func mwrsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		preset     string
		size       float64
		deckHeight float64
		ropes      int
		steps      bool
		table      bool
		chairs     int
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwrsDefaultPreset, "wrestling arena `style`: pro, cage, hex, indie, ramp, or mat; kiln gen mesh boxing is the full version of boxing")
	fs.Float64Var(&size, "size", mwrsDefaultSize, "ring width or mat diameter in meters (2.0..20.0)")
	fs.Float64Var(&deckHeight, "deck-height", mwrsDefaultDeckHeight, "elevated ring deck `height` above Y=0 in meters (0.2..3.0)")
	fs.IntVar(&ropes, "ropes", mwrsDefaultRopes, "number of tensioned rope `tiers` (3 or 4)")
	fs.BoolVar(&steps, "steps", true, "include diamond-plate steel corner steps")
	fs.BoolVar(&table, "table", false, "include ringside announcer table with monitors")
	fs.IntVar(&chairs, "chairs", 0, "number of ringside folding `chairs` (0..16; indie defaults to 6 if unset)")
	fs.Int64Var(&seed, "seed", mwrsDefaultSeed, "deterministic PRNG `seed` for prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh wrestling takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh wrestling needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "pro", "cage", "hex", "indie", "ramp", "mat":
		default:
			return clikit.Usagef("-style must be pro, cage, hex, indie, ramp, or mat, got %q", preset)
		}

		if math.IsNaN(size) || math.IsInf(size, 0) || size < 2.0 || size > 20.0 {
			return clikit.Usagef("-size must be finite and in [2.0, 20.0], got %v", size)
		}
		if math.IsNaN(deckHeight) || math.IsInf(deckHeight, 0) || deckHeight < 0.2 || deckHeight > 3.0 {
			return clikit.Usagef("-deck-height must be finite and in [0.2, 3.0], got %v", deckHeight)
		}
		if ropes != 3 && ropes != 4 {
			return clikit.Usagef("-ropes must be 3 or 4, got %d", ropes)
		}
		if chairs < 0 || chairs > 16 {
			return clikit.Usagef("-chairs must be in [0, 16], got %d", chairs)
		}

		chairsExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "chairs" {
				chairsExplicit = true
			}
		})

		opts := mwrsOptions{
			Preset:         preset,
			Size:           size,
			DeckHeight:     deckHeight,
			Ropes:          ropes,
			Steps:          steps,
			Table:          table,
			Chairs:         chairs,
			ChairsExplicit: chairsExplicit,
			Seed:           seed,
		}

		rep, err := mwrsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwrsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwrestling"},
			mwrsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2f, deckHeight=%.2f, ropes=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Size, rep.DeckHeight, rep.Ropes, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mwrsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mwrsRNG struct {
	state uint64
}

func mwrsNewRNG(seed int64) *mwrsRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mwrsRNG{state: s}
}

func (r *mwrsRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mwrsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mwrsRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func mwrsWriteGLB(outPath string, opts mwrsOptions) (mwrsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwrsReport{}, errors.New("gen mesh wrestling: output path is required")
	}

	built, rep, err := mwrsBuildScene(opts)
	if err != nil {
		return mwrsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwrsReport{}, fmt.Errorf("gen mesh wrestling: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwrsReport{}, fmt.Errorf("gen mesh wrestling: mkdir: %w", err)
	}
	if err := mwrsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwrsReport{}, fmt.Errorf("gen mesh wrestling: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mwrsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwrestling-*.tmp")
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

func mwrsBuildScene(opts mwrsOptions) (*scenemodel.Built, mwrsReport, error) {
	effectiveChairs := opts.Chairs
	if opts.Preset == "indie" && !opts.ChairsExplicit {
		effectiveChairs = 6
	}
	effectiveDeckH := opts.DeckHeight
	if opts.Preset == "indie" {
		effectiveDeckH = math.Max(0.2, opts.DeckHeight*0.85)
	}
	if opts.Preset == "mat" {
		effectiveDeckH = 0.08
	}

	var slots [mwrsSlotCount]*mwrsSubmesh
	for i := range slots {
		slots[i] = &mwrsSubmesh{}
	}
	rng := mwrsNewRNG(opts.Seed)

	switch opts.Preset {
	case "pro":
		mwrsBuildSquareRing(&slots, opts.Size, effectiveDeckH, opts.Ropes, false, rng)
		if opts.Steps {
			mwrsAddCornerSteps(&slots, opts.Size*0.5, effectiveDeckH, true)
		}
		if opts.Table {
			mwrsAddAnnouncerTable(&slots, 0, opts.Size*0.5+1.85, 0, rng)
		}
		if effectiveChairs > 0 {
			mwrsAddRingsideChairs(&slots, opts.Size*0.5+1.65, effectiveChairs, opts.Table, rng)
		}

	case "cage":
		mwrsBuildSquareRing(&slots, opts.Size, effectiveDeckH, opts.Ropes, false, rng)
		mwrsAddSteelCage(&slots, opts.Size, effectiveDeckH)
		if opts.Steps {
			mwrsAddCornerSteps(&slots, opts.Size*0.5, effectiveDeckH, true)
		}
		if opts.Table {
			mwrsAddAnnouncerTable(&slots, 0, opts.Size*0.5+2.05, 0, rng)
		}
		if effectiveChairs > 0 {
			mwrsAddRingsideChairs(&slots, opts.Size*0.5+1.85, effectiveChairs, opts.Table, rng)
		}

	case "hex":
		mwrsBuildHexRing(&slots, opts.Size, effectiveDeckH, opts.Ropes, rng)
		if opts.Steps {
			// Place steel steps outside the +X vertex of the hexagon.
			mwrsAddHexSteps(&slots, opts.Size*0.5, effectiveDeckH)
		}
		if opts.Table {
			mwrsAddAnnouncerTable(&slots, 0, opts.Size*0.5+1.85, 0, rng)
		}
		if effectiveChairs > 0 {
			mwrsAddRingsideChairs(&slots, opts.Size*0.5+1.75, effectiveChairs, opts.Table, rng)
		}

	case "indie":
		ringSize := opts.Size * 0.85
		if ringSize < 2.0 {
			ringSize = 2.0
		}
		mwrsBuildSquareRing(&slots, ringSize, effectiveDeckH, opts.Ropes, true, rng)
		mwrsAddGuardrail(&slots, ringSize*0.5+1.55)
		if opts.Steps {
			mwrsAddCornerSteps(&slots, ringSize*0.5, effectiveDeckH, false)
		}
		if opts.Table {
			mwrsAddAnnouncerTable(&slots, 0, ringSize*0.5+2.35, 0, rng)
		}
		if effectiveChairs > 0 {
			mwrsAddRingsideChairs(&slots, ringSize*0.5+2.15, effectiveChairs, opts.Table, rng)
		}

	case "ramp":
		mwrsBuildSquareRing(&slots, opts.Size, effectiveDeckH, opts.Ropes, false, rng)
		mwrsAddEntranceRamp(&slots, opts.Size, effectiveDeckH)
		if opts.Steps {
			mwrsAddCornerSteps(&slots, opts.Size*0.5, effectiveDeckH, true)
		}
		if opts.Table {
			mwrsAddAnnouncerTable(&slots, 0, opts.Size*0.5+1.85, 0, rng)
		}
		if effectiveChairs > 0 {
			mwrsAddRingsideChairs(&slots, opts.Size*0.5+1.65, effectiveChairs, opts.Table, rng)
		}

	case "mat":
		mwrsBuildOlympicMat(&slots, opts.Size, effectiveDeckH, rng)
		// Olympic mat always includes a scorer's table, plus optional extra chairs.
		mwrsAddScorersTable(&slots, 0, opts.Size*0.5+1.45, rng)
		if opts.Table {
			mwrsAddAnnouncerTable(&slots, 0, -(opts.Size*0.5 + 1.55), math.Pi, rng)
		}
		if effectiveChairs > 0 {
			mwrsAddRingsideChairs(&slots, opts.Size*0.5+1.55, effectiveChairs, true, rng)
		}
	}

	materials := mwrsPresetMaterials(opts.Preset)
	parts := make([]scenemodel.Part, 0, int(mwrsSlotCount))
	matNames := make([]string, 0, int(mwrsSlotCount))

	for s := mwrsSlot(0); s < mwrsSlotCount; s++ {
		sub := slots[s]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   materials[s],
		})
		matNames = append(matNames, materials[s].Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("wrestling_" + opts.Preset)
	if err := root.AddChild(node); err != nil {
		return nil, mwrsReport{}, fmt.Errorf("gen mesh wrestling: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"wrestling": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "wrestling",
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

	rep := mwrsReport{
		Preset:     opts.Preset,
		Size:       opts.Size,
		DeckHeight: effectiveDeckH,
		Ropes:      opts.Ropes,
		Steps:      opts.Steps,
		Table:      opts.Table,
		Chairs:     effectiveChairs,
		Seed:       opts.Seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mwrsCleanVec3(bMin),
		BoundsMax:  mwrsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwrsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mwrsSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mwrsColor(r, g, b float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mwrsSRGBToLinear(r),
		Y: mwrsSRGBToLinear(g),
		Z: mwrsSRGBToLinear(b),
		W: 1,
	}
}

func mwrsPresetMaterials(preset string) [mwrsSlotCount]scenemodel.Material {
	canvasColor := mwrsColor(0.88, 0.86, 0.80)
	apronColor := mwrsColor(0.11, 0.12, 0.15)
	postColor := mwrsColor(0.18, 0.22, 0.30)
	if preset == "indie" {
		canvasColor = mwrsColor(0.80, 0.78, 0.71)
		apronColor = mwrsColor(0.16, 0.14, 0.14)
		postColor = mwrsColor(0.28, 0.28, 0.30)
	} else if preset == "hex" {
		canvasColor = mwrsColor(0.84, 0.88, 0.90)
		apronColor = mwrsColor(0.10, 0.16, 0.28)
		postColor = mwrsColor(0.74, 0.16, 0.16)
	} else if preset == "mat" {
		canvasColor = mwrsColor(0.86, 0.70, 0.18) // Olympic yellow wrestling circle
		apronColor = mwrsColor(0.15, 0.32, 0.62)  // Olympic blue outer mat
	}

	return [mwrsSlotCount]scenemodel.Material{
		mwrsSlotCanvas: {
			Name:      "wrestling_canvas",
			BaseColor: canvasColor,
			Roughness: 0.88,
			Metallic:  0.0,
		},
		mwrsSlotApron: {
			Name:      "wrestling_apron",
			BaseColor: apronColor,
			Roughness: 0.82,
			Metallic:  0.02,
		},
		mwrsSlotPost: {
			Name:      "wrestling_steel_post",
			BaseColor: postColor,
			Roughness: 0.36,
			Metallic:  0.78,
		},
		mwrsSlotRopeRed: {
			Name:      "wrestling_rope_red",
			BaseColor: mwrsColor(0.78, 0.13, 0.14),
			Roughness: 0.62,
			Metallic:  0.04,
		},
		mwrsSlotRopeWhite: {
			Name:      "wrestling_rope_white",
			BaseColor: mwrsColor(0.92, 0.92, 0.93),
			Roughness: 0.60,
			Metallic:  0.04,
		},
		mwrsSlotRopeBlue: {
			Name:      "wrestling_rope_blue",
			BaseColor: mwrsColor(0.12, 0.28, 0.74),
			Roughness: 0.62,
			Metallic:  0.04,
		},
		mwrsSlotTurnbuckle: {
			Name:      "wrestling_turnbuckle_pad",
			BaseColor: mwrsColor(0.14, 0.15, 0.18),
			Roughness: 0.48,
			Metallic:  0.05,
		},
		mwrsSlotSteps: {
			Name:      "wrestling_steel_steps",
			BaseColor: mwrsColor(0.66, 0.69, 0.73),
			Roughness: 0.32,
			Metallic:  0.88,
		},
		mwrsSlotCage: {
			Name:      "wrestling_steel_cage",
			BaseColor: mwrsColor(0.54, 0.57, 0.62),
			Roughness: 0.38,
			Metallic:  0.86,
		},
		mwrsSlotLED: {
			Name:      "wrestling_led_trim",
			BaseColor: mwrsColor(0.22, 0.72, 0.98),
			Emissive:  math3d.Vec3{X: 0.35, Y: 1.45, Z: 2.20},
			Roughness: 0.22,
			Metallic:  0.10,
		},
		mwrsSlotTable: {
			Name:      "wrestling_announcer_table",
			BaseColor: mwrsColor(0.18, 0.18, 0.20),
			Roughness: 0.45,
			Metallic:  0.12,
		},
	}
}

// mwrsBuildSquareRing constructs an elevated 4-post wrestling ring grounded on Y=0.
func mwrsBuildSquareRing(slots *[mwrsSlotCount]*mwrsSubmesh, size, deckH float64, ropes int, indie bool, rng *mwrsRNG) {
	half := size * 0.5
	matThick := 0.12
	skirtH := deckH - matThick
	if skirtH < 0.06 {
		skirtH = 0.06
		matThick = deckH - skirtH
	}

	// Canvas mat deck top.
	mwrsAddBox(slots[mwrsSlotCanvas], -half, deckH-matThick, -half, half, deckH, half)

	// Center canvas ring decal frame (subtle raised seam/border strip on top of canvas).
	borderIn := half - 0.35
	if borderIn > 0.4 {
		mwrsAddBox(slots[mwrsSlotApron], -borderIn, deckH, -borderIn, borderIn, deckH+0.004, -borderIn+0.04)
		mwrsAddBox(slots[mwrsSlotApron], -borderIn, deckH, borderIn-0.04, borderIn, deckH+0.004, borderIn)
		mwrsAddBox(slots[mwrsSlotApron], -borderIn, deckH, -borderIn+0.04, -borderIn+0.04, deckH+0.004, borderIn-0.04)
		mwrsAddBox(slots[mwrsSlotApron], borderIn-0.04, deckH, -borderIn+0.04, borderIn, deckH+0.004, borderIn-0.04)
	}

	// Dark fabric apron skirt extending down to Y=0.02, plus under-ring steel legs grounded at Y=0.
	skirtInset := 0.04
	mwrsAddBox(slots[mwrsSlotApron], -half+skirtInset, 0.02, -half+skirtInset, half-skirtInset, deckH-matThick, half-skirtInset)

	// Under-ring steel support feet grounded cleanly at Y=0.
	footInset := half - 0.22
	legSize := 0.10
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * footInset
			cz := sz * footInset
			mwrsAddBox(slots[mwrsSlotPost], cx-legSize*0.5, 0, cz-legSize*0.5, cx+legSize*0.5, deckH-matThick, cz+legSize*0.5)
		}
	}
	// Center steel support beam under the apron.
	mwrsAddBox(slots[mwrsSlotPost], -0.09, 0, -0.09, 0.09, deckH-matThick, 0.09)

	// Corner posts.
	postOffset := half - 0.14
	postRadius := 0.075
	if indie {
		postRadius = 0.06
	}
	postTopY := deckH + 1.48
	if ropes == 4 {
		postTopY = deckH + 1.62
	}

	corners := [4][2]float64{
		{-postOffset, -postOffset},
		{postOffset, -postOffset},
		{postOffset, postOffset},
		{-postOffset, postOffset},
	}

	for _, c := range corners {
		// Main vertical steel post grounded at Y=0.
		mwrsAddCylinder(slots[mwrsSlotPost], c[0], 0, c[1], postRadius, postTopY, 12)
		// Base flange collar on Y=0.
		mwrsAddCylinder(slots[mwrsSlotSteps], c[0], 0, c[1], postRadius*1.55, 0.04, 12)
		// Top finial cap.
		mwrsAddCylinder(slots[mwrsSlotSteps], c[0], postTopY, c[1], postRadius*1.15, 0.05, 12)
	}

	// Tensioned rope tiers and corner turnbuckles.
	ropeOffsets := mwrsRopeHeights(deckH, ropes)
	ropeInset := 0.34
	ropeRadius := 0.018

	for tierIdx, ry := range ropeOffsets {
		ropeSlot := mwrsRopeSlotForTier(tierIdx, ropes)
		for i := 0; i < 4; i++ {
			cA := corners[i]
			cB := corners[(i+1)%4]

			// Direction from corner A to corner B.
			dx := cB[0] - cA[0]
			dz := cB[1] - cA[1]
			segLen := math.Hypot(dx, dz)
			ux, uz := dx/segLen, dz/segLen

			// Inward corner diagonal for turnbuckle attachment point.
			ax := cA[0] + ux*ropeInset
			az := cA[1] + uz*ropeInset
			bx := cB[0] - ux*ropeInset
			bz := cB[1] - uz*ropeInset

			// Slight realistic catenary sag along each rope span.
			sag := 0.012 + rng.rangeF(0, 0.006)
			const spanSteps = 6
			prev := math3d.Vec3{X: float32(ax), Y: float32(ry), Z: float32(az)}
			for s := 1; s <= spanSteps; s++ {
				t := float64(s) / float64(spanSteps)
				px := ax + (bx-ax)*t
				pz := az + (bz-az)*t
				py := ry - 4.0*sag*t*(1.0-t)
				cur := math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}
				mwrsAddTube(slots[ropeSlot], prev, cur, ropeRadius, 8)
				prev = cur
			}

			// Steel turnbuckle hook rod from post to rope end at corner A.
			postPt := math3d.Vec3{X: float32(cA[0]), Y: float32(ry), Z: float32(cA[1])}
			ropePtA := math3d.Vec3{X: float32(ax), Y: float32(ry), Z: float32(az)}
			mwrsAddTube(slots[mwrsSlotSteps], postPt, ropePtA, 0.010, 6)

			// Steel turnbuckle hook rod at corner B.
			postPtB := math3d.Vec3{X: float32(cB[0]), Y: float32(ry), Z: float32(cB[1])}
			ropePtB := math3d.Vec3{X: float32(bx), Y: float32(ry), Z: float32(bz)}
			mwrsAddTube(slots[mwrsSlotSteps], postPtB, ropePtB, 0.010, 6)
		}

		// Padded turnbuckle cushions in each corner.
		for ci, c := range corners {
			inX := -math.Copysign(1, c[0])
			inZ := -math.Copysign(1, c[1])
			padX := c[0] + inX*0.18
			padZ := c[1] + inZ*0.18
			yaw := math.Atan2(inX, inZ)
			padSlot := mwrsSlotTurnbuckle
			if !indie && (ci == 0 || ci == 2) && tierIdx == len(ropeOffsets)-1 {
				padSlot = mwrsSlotRopeRed
			} else if !indie && (ci == 1 || ci == 3) && tierIdx == len(ropeOffsets)-1 {
				padSlot = mwrsSlotRopeBlue
			}
			mwrsAddOrientedBox(slots[padSlot], padX, ry, padZ, 0.12, 0.24, 0.14, yaw)
		}
	}
}

// mwrsBuildHexRing constructs a 6-sided lucha libre hexagonal ring grounded on Y=0.
func mwrsBuildHexRing(slots *[mwrsSlotCount]*mwrsSubmesh, size, deckH float64, ropes int, rng *mwrsRNG) {
	radius := size * 0.5
	matThick := 0.12
	skirtH := deckH - matThick
	if skirtH < 0.06 {
		skirtH = 0.06
		matThick = deckH - skirtH
	}

	// Hexagonal canvas mat and apron skirt.
	mwrsAddPrism(slots[mwrsSlotCanvas], 0, deckH-matThick, 0, radius, matThick, 6, 0)
	mwrsAddPrism(slots[mwrsSlotApron], 0, 0.02, 0, radius-0.04, deckH-matThick-0.02, 6, 0)

	// Under-ring center support column grounded at Y=0.
	mwrsAddCylinder(slots[mwrsSlotPost], 0, 0, 0, 0.18, deckH-matThick, 12)

	postRadius := 0.07
	postTopY := deckH + 1.48
	if ropes == 4 {
		postTopY = deckH + 1.62
	}
	postRingR := radius - 0.14

	var corners [6][2]float64
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		cx := math.Cos(ang) * postRingR
		cz := math.Sin(ang) * postRingR
		corners[i] = [2]float64{cx, cz}

		mwrsAddCylinder(slots[mwrsSlotPost], cx, 0, cz, postRadius, postTopY, 12)
		mwrsAddCylinder(slots[mwrsSlotSteps], cx, 0, cz, postRadius*1.5, 0.04, 12)
		mwrsAddCylinder(slots[mwrsSlotSteps], cx, postTopY, cz, postRadius*1.15, 0.05, 12)
	}

	ropeOffsets := mwrsRopeHeights(deckH, ropes)
	ropeInset := 0.28
	ropeRadius := 0.017

	for tierIdx, ry := range ropeOffsets {
		ropeSlot := mwrsRopeSlotForTier(tierIdx, ropes)
		for i := 0; i < 6; i++ {
			cA := corners[i]
			cB := corners[(i+1)%6]
			dx := cB[0] - cA[0]
			dz := cB[1] - cA[1]
			segLen := math.Hypot(dx, dz)
			ux, uz := dx/segLen, dz/segLen

			ax := cA[0] + ux*ropeInset
			az := cA[1] + uz*ropeInset
			bx := cB[0] - ux*ropeInset
			bz := cB[1] - uz*ropeInset

			sag := 0.010 + rng.rangeF(0, 0.005)
			const spanSteps = 5
			prev := math3d.Vec3{X: float32(ax), Y: float32(ry), Z: float32(az)}
			for s := 1; s <= spanSteps; s++ {
				t := float64(s) / float64(spanSteps)
				px := ax + (bx-ax)*t
				pz := az + (bz-az)*t
				py := ry - 4.0*sag*t*(1.0-t)
				cur := math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}
				mwrsAddTube(slots[ropeSlot], prev, cur, ropeRadius, 8)
				prev = cur
			}

			postPtA := math3d.Vec3{X: float32(cA[0]), Y: float32(ry), Z: float32(cA[1])}
			mwrsAddTube(slots[mwrsSlotSteps], postPtA, math3d.Vec3{X: float32(ax), Y: float32(ry), Z: float32(az)}, 0.009, 6)
			postPtB := math3d.Vec3{X: float32(cB[0]), Y: float32(ry), Z: float32(cB[1])}
			mwrsAddTube(slots[mwrsSlotSteps], postPtB, math3d.Vec3{X: float32(bx), Y: float32(ry), Z: float32(bz)}, 0.009, 6)
		}

		for i, c := range corners {
			ang := float64(i) * math.Pi / 3.0
			padX := c[0] - math.Cos(ang)*0.16
			padZ := c[1] - math.Sin(ang)*0.16
			yaw := math.Atan2(-math.Cos(ang), -math.Sin(ang))
			mwrsAddOrientedBox(slots[mwrsSlotTurnbuckle], padX, ry, padZ, 0.11, 0.22, 0.13, yaw)
		}
	}
}

// mwrsAddSteelCage surrounds a square ring with tall chain-link steel cage panels and a top truss frame.
func mwrsAddSteelCage(slots *[mwrsSlotCount]*mwrsSubmesh, size, deckH float64) {
	cageHalf := size*0.5 + 0.16
	cageBottom := deckH - 0.04
	cageTop := deckH + 4.2
	trussH := 0.24
	frameThick := 0.055

	// Corner vertical main columns grounded at Y=0 up to cageTop + trussH.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * cageHalf
			cz := sz * cageHalf
			mwrsAddBox(slots[mwrsSlotCage], cx-frameThick, 0, cz-frameThick, cx+frameThick, cageTop+trussH, cz+frameThick)
		}
	}

	// Four cage walls with vertical & horizontal bars and diagonal chain-link bracing.
	panelCount := 4
	barRadius := 0.011

	for side := 0; side < 4; side++ {
		var x0, z0, x1, z1 float64
		switch side {
		case 0: // -Z wall
			x0, z0, x1, z1 = -cageHalf, -cageHalf, cageHalf, -cageHalf
		case 1: // +X wall
			x0, z0, x1, z1 = cageHalf, -cageHalf, cageHalf, cageHalf
		case 2: // +Z wall
			x0, z0, x1, z1 = cageHalf, cageHalf, -cageHalf, cageHalf
		case 3: // -X wall
			x0, z0, x1, z1 = -cageHalf, cageHalf, -cageHalf, -cageHalf
		}

		// Top truss double rail.
		mwrsAddTube(slots[mwrsSlotCage],
			math3d.Vec3{X: float32(x0), Y: float32(cageTop), Z: float32(z0)},
			math3d.Vec3{X: float32(x1), Y: float32(cageTop), Z: float32(z1)}, 0.032, 8)
		mwrsAddTube(slots[mwrsSlotCage],
			math3d.Vec3{X: float32(x0), Y: float32(cageTop + trussH), Z: float32(z0)},
			math3d.Vec3{X: float32(x1), Y: float32(cageTop + trussH), Z: float32(z1)}, 0.032, 8)
		// Bottom sill rail.
		mwrsAddTube(slots[mwrsSlotCage],
			math3d.Vec3{X: float32(x0), Y: float32(cageBottom), Z: float32(z0)},
			math3d.Vec3{X: float32(x1), Y: float32(cageBottom), Z: float32(z1)}, 0.030, 8)

		// Top truss zig-zag webbing.
		trussSegs := 10
		for k := 0; k < trussSegs; k++ {
			t0 := float64(k) / float64(trussSegs)
			t1 := float64(k+1) / float64(trussSegs)
			ax, az := x0+(x1-x0)*t0, z0+(z1-z0)*t0
			bx, bz := x0+(x1-x0)*t1, z0+(z1-z0)*t1
			yA, yB := cageTop, cageTop+trussH
			if k%2 == 1 {
				yA, yB = cageTop+trussH, cageTop
			}
			mwrsAddTube(slots[mwrsSlotCage],
				math3d.Vec3{X: float32(ax), Y: float32(yA), Z: float32(az)},
				math3d.Vec3{X: float32(bx), Y: float32(yB), Z: float32(bz)}, 0.014, 6)
		}

		// Panel mullions.
		for p := 1; p < panelCount; p++ {
			t := float64(p) / float64(panelCount)
			mx := x0 + (x1-x0)*t
			mz := z0 + (z1-z0)*t
			mwrsAddTube(slots[mwrsSlotCage],
				math3d.Vec3{X: float32(mx), Y: float32(cageBottom), Z: float32(mz)},
				math3d.Vec3{X: float32(mx), Y: float32(cageTop), Z: float32(mz)}, 0.024, 6)
		}

		// Horizontal chain-link wire bands.
		horizRows := 8
		for r := 1; r < horizRows; r++ {
			y := cageBottom + (cageTop-cageBottom)*float64(r)/float64(horizRows)
			mwrsAddTube(slots[mwrsSlotCage],
				math3d.Vec3{X: float32(x0), Y: float32(y), Z: float32(z0)},
				math3d.Vec3{X: float32(x1), Y: float32(y), Z: float32(z1)}, barRadius, 6)
		}

		// Vertical chain-link wires.
		vertCols := 12
		for c := 1; c < vertCols; c++ {
			t := float64(c) / float64(vertCols)
			vx := x0 + (x1-x0)*t
			vz := z0 + (z1-z0)*t
			mwrsAddTube(slots[mwrsSlotCage],
				math3d.Vec3{X: float32(vx), Y: float32(cageBottom), Z: float32(vz)},
				math3d.Vec3{X: float32(vx), Y: float32(cageTop), Z: float32(vz)}, barRadius, 6)
		}

		// Diagonal X-brace inside each panel for recognizable chain-link mesh silhouette.
		for p := 0; p < panelCount; p++ {
			t0 := float64(p) / float64(panelCount)
			t1 := float64(p+1) / float64(panelCount)
			ax, az := x0+(x1-x0)*t0, z0+(z1-z0)*t0
			bx, bz := x0+(x1-x0)*t1, z0+(z1-z0)*t1
			mwrsAddTube(slots[mwrsSlotCage],
				math3d.Vec3{X: float32(ax), Y: float32(cageBottom), Z: float32(az)},
				math3d.Vec3{X: float32(bx), Y: float32(cageTop), Z: float32(bz)}, 0.009, 5)
			mwrsAddTube(slots[mwrsSlotCage],
				math3d.Vec3{X: float32(bx), Y: float32(cageBottom), Z: float32(bz)},
				math3d.Vec3{X: float32(ax), Y: float32(cageTop), Z: float32(az)}, 0.009, 5)
		}
	}
}

// mwrsAddCornerSteps places diamond-plate steel ring steps grounded at Y=0 outside one or two corners.
func mwrsAddCornerSteps(slots *[mwrsSlotCount]*mwrsSubmesh, half, deckH float64, bothCorners bool) {
	stepW := 0.95
	stepD := 0.34
	numTreads := 3
	treadH := (deckH * 0.78) / float64(numTreads)

	placeAt := func(cx, cz, dirX float64) {
		for i := 0; i < numTreads; i++ {
			yTop := treadH * float64(numTreads-i)
			xStart := cx + dirX*(float64(i)*stepD)
			xEnd := xStart + dirX*stepD
			xMin, xMax := math.Min(xStart, xEnd), math.Max(xStart, xEnd)
			mwrsAddBox(slots[mwrsSlotSteps], xMin, 0, cz-stepW*0.5, xMax, yTop, cz+stepW*0.5)
		}
	}

	// Front-right corner (+X side, near +Z corner).
	placeAt(half+0.06, half-0.75, 1)
	if bothCorners {
		// Opposite back-left corner (-X side, near -Z corner).
		placeAt(-half-0.06, -half+0.75, -1)
	}
}

// mwrsAddHexSteps places steel steps outside the +X vertex of a hexagonal ring.
func mwrsAddHexSteps(slots *[mwrsSlotCount]*mwrsSubmesh, radius, deckH float64) {
	stepW := 0.88
	stepD := 0.32
	numTreads := 3
	treadH := (deckH * 0.78) / float64(numTreads)

	baseX := radius + 0.05
	for i := 0; i < numTreads; i++ {
		yTop := treadH * float64(numTreads-i)
		xMin := baseX + float64(i)*stepD
		xMax := xMin + stepD
		mwrsAddBox(slots[mwrsSlotSteps], xMin, 0, -stepW*0.5, xMax, yTop, stepW*0.5)
	}
}

// mwrsAddGuardrail builds a steel crowd barricade around an indie gym ring.
func mwrsAddGuardrail(slots *[mwrsSlotCount]*mwrsSubmesh, half float64) {
	railH := 0.98
	railR := 0.022
	gap := 0.75 // Entrance aisle gap on -Z side.

	addSegment := func(x0, z0, x1, z1 float64) {
		// Top & bottom horizontal rails.
		mwrsAddTube(slots[mwrsSlotPost],
			math3d.Vec3{X: float32(x0), Y: float32(railH), Z: float32(z0)},
			math3d.Vec3{X: float32(x1), Y: float32(railH), Z: float32(z1)}, railR, 6)
		mwrsAddTube(slots[mwrsSlotPost],
			math3d.Vec3{X: float32(x0), Y: 0.12, Z: float32(z0)},
			math3d.Vec3{X: float32(x1), Y: 0.12, Z: float32(z1)}, railR, 6)

		dist := math.Hypot(x1-x0, z1-z0)
		bars := int(math.Max(2, math.Round(dist/0.55)))
		for i := 0; i <= bars; i++ {
			t := float64(i) / float64(bars)
			px := x0 + (x1-x0)*t
			pz := z0 + (z1-z0)*t
			mwrsAddCylinder(slots[mwrsSlotPost], px, 0, pz, 0.016, railH, 6)
		}
	}

	// +Z, +X, -X full sides.
	addSegment(-half, half, half, half)
	addSegment(half, -half, half, half)
	addSegment(-half, -half, -half, half)
	// -Z side split for entrance aisle.
	addSegment(-half, -half, -gap, -half)
	addSegment(gap, -half, half, -half)
}

// mwrsAddEntranceRamp connects an elevated LED-trimmed entrance ramp and stage arch to the -Z side of the ring.
func mwrsAddEntranceRamp(slots *[mwrsSlotCount]*mwrsSubmesh, size, deckH float64) {
	ringHalf := size * 0.5
	rampW := math.Max(1.8, size*0.36)
	rampLen := math.Max(5.5, size*1.15)
	rampH := deckH * 0.72
	zStart := -ringHalf - 0.15
	zEnd := zStart - rampLen

	// Main elevated ramp deck grounded on Y=0.
	mwrsAddBox(slots[mwrsSlotApron], -rampW*0.5, 0, zEnd, rampW*0.5, rampH, zStart)
	// Walkway metallic tread surface.
	mwrsAddBox(slots[mwrsSlotSteps], -rampW*0.42, rampH, zEnd, rampW*0.42, rampH+0.03, zStart)

	// Side LED trim rails along both edges of the ramp.
	ledW := 0.08
	ledH := 0.07
	mwrsAddBox(slots[mwrsSlotLED], -rampW*0.5, rampH, zEnd, -rampW*0.5+ledW, rampH+ledH, zStart)
	mwrsAddBox(slots[mwrsSlotLED], rampW*0.5-ledW, rampH, zEnd, rampW*0.5, rampH+ledH, zStart)

	// Entrance stage platform at the far end (-Z).
	stageW := rampW * 2.2
	stageD := 2.4
	stageH := rampH + 0.18
	mwrsAddBox(slots[mwrsSlotApron], -stageW*0.5, 0, zEnd-stageD, stageW*0.5, stageH, zEnd)
	mwrsAddBox(slots[mwrsSlotLED], -stageW*0.5, stageH, zEnd-0.08, stageW*0.5, stageH+0.06, zEnd)

	// Stage truss arch & LED video wall columns.
	archH := stageH + 3.6
	colW := 0.28
	colZ := zEnd - stageD*0.65
	mwrsAddBox(slots[mwrsSlotCage], -stageW*0.45, 0, colZ-colW*0.5, -stageW*0.45+colW, archH, colZ+colW*0.5)
	mwrsAddBox(slots[mwrsSlotCage], stageW*0.45-colW, 0, colZ-colW*0.5, stageW*0.45, archH, colZ+colW*0.5)
	// Top overhead truss header.
	mwrsAddBox(slots[mwrsSlotCage], -stageW*0.45, archH-0.32, colZ-colW*0.5, stageW*0.45, archH, colZ+colW*0.5)
	// Emissive Titantron LED banner across the top arch.
	mwrsAddBox(slots[mwrsSlotLED], -stageW*0.38, archH-1.15, colZ+colW*0.5, stageW*0.38, archH-0.36, colZ+colW*0.5+0.06)
}

// mwrsBuildOlympicMat creates a circular Olympic/amateur padded wrestling mat grounded at Y=0.
func mwrsBuildOlympicMat(slots *[mwrsSlotCount]*mwrsSubmesh, size, matH float64, rng *mwrsRNG) {
	outerR := size * 0.5
	const segs = 36

	// Outer blue padded circular mat grounded at Y=0.
	mwrsAddPrism(slots[mwrsSlotApron], 0, 0, 0, outerR, matH, segs, 0)

	// Red passivity / boundary ring flush on top.
	passOuter := outerR * 0.80
	passInner := outerR * 0.68
	mwrsAddRingAnnulus(slots[mwrsSlotRopeRed], 0, matH+0.004, 0, passInner, passOuter, segs)

	// Inner yellow wrestling area disk.
	mwrsAddPrism(slots[mwrsSlotCanvas], 0, matH, 0, passInner, 0.006, segs, 0)

	// Center starting circle.
	centerOuter := outerR * 0.14
	centerInner := outerR * 0.11
	mwrsAddRingAnnulus(slots[mwrsSlotRopeRed], 0, matH+0.010, 0, centerInner, centerOuter, 24)

	// Red and blue corner starting marks on opposite sides.
	markD := outerR * 0.24
	mwrsAddBox(slots[mwrsSlotRopeRed], -markD-0.12, matH+0.006, -0.05, -markD+0.12, matH+0.012, 0.05)
	mwrsAddBox(slots[mwrsSlotRopeBlue], markD-0.12, matH+0.006, -0.05, markD+0.12, matH+0.012, 0.05)

	// Subtle mat corner tie-down pads around perimeter.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25 + rng.rangeF(-0.02, 0.02)
		px := math.Cos(ang) * (outerR + 0.12)
		pz := math.Sin(ang) * (outerR + 0.12)
		mwrsAddOrientedBox(slots[mwrsSlotTurnbuckle], px, matH*0.5, pz, 0.24, matH, 0.14, ang)
	}
}

// mwrsAddAnnouncerTable places a ringside announcer table with draped front, steel legs, and two monitors.
func mwrsAddAnnouncerTable(slots *[mwrsSlotCount]*mwrsSubmesh, cx, cz, yaw float64, rng *mwrsRNG) {
	tableW := 2.10
	tableD := 0.82
	tableH := 0.78
	topThick := 0.06

	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	toWorld := func(lx, lz float64) (float64, float64) {
		return cx + lx*cosY + lz*sinY, cz - lx*sinY + lz*cosY
	}

	// Table top.
	mwrsAddOrientedBox(slots[mwrsSlotTable], cx, tableH-topThick*0.5, cz, tableW, topThick, tableD, yaw)
	// Front broadcast skirt panel.
	fx, fz := toWorld(0, -tableD*0.44)
	mwrsAddOrientedBox(slots[mwrsSlotApron], fx, (tableH-topThick)*0.5+0.02, fz, tableW-0.06, tableH-topThick-0.04, 0.04, yaw)

	// Four steel legs grounded at Y=0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := toWorld(sx*(tableW*0.44), sz*(tableD*0.40))
			mwrsAddCylinder(slots[mwrsSlotSteps], lx, 0, lz, 0.024, tableH-topThick, 8)
		}
	}

	// Two broadcast monitors on top of the table.
	for _, mx := range []float64{-0.52, 0.52} {
		wx, wz := toWorld(mx+rng.rangeF(-0.03, 0.03), -0.05)
		mwrsAddOrientedBox(slots[mwrsSlotTable], wx, tableH+0.14, wz, 0.42, 0.26, 0.08, yaw)
		// Subtle illuminated monitor screen bezel.
		sx, sz := toWorld(mx, 0.00)
		mwrsAddOrientedBox(slots[mwrsSlotLED], sx, tableH+0.14, sz, 0.36, 0.20, 0.02, yaw)
	}

	// Two announcer chairs behind the table.
	for _, ax := range []float64{-0.55, 0.55} {
		wx, wz := toWorld(ax, tableD*0.82)
		mwrsAddFoldingChair(slots, wx, wz, yaw+math.Pi+rng.rangeF(-0.12, 0.12))
	}
}

// mwrsAddScorersTable builds a compact Olympic scorer's table with digital scoreboard and two chairs.
func mwrsAddScorersTable(slots *[mwrsSlotCount]*mwrsSubmesh, cx, cz float64, rng *mwrsRNG) {
	tableW := 1.75
	tableD := 0.72
	tableH := 0.76
	topThick := 0.05

	mwrsAddBox(slots[mwrsSlotTable], cx-tableW*0.5, tableH-topThick, cz-tableD*0.5, cx+tableW*0.5, tableH, cz+tableD*0.5)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mwrsAddCylinder(slots[mwrsSlotSteps], cx+sx*(tableW*0.44), 0, cz+sz*(tableD*0.40), 0.022, tableH-topThick, 8)
		}
	}
	// Digital bout scoreboard facing the mat (-Z).
	mwrsAddBox(slots[mwrsSlotTable], cx-0.44, tableH, cz-0.12, cx+0.44, tableH+0.36, cz+0.08)
	mwrsAddBox(slots[mwrsSlotLED], cx-0.38, tableH+0.05, cz-0.14, cx+0.38, tableH+0.31, cz-0.11)

	mwrsAddFoldingChair(slots, cx-0.45, cz+0.68, math.Pi+rng.rangeF(-0.1, 0.1))
	mwrsAddFoldingChair(slots, cx+0.45, cz+0.68, math.Pi+rng.rangeF(-0.1, 0.1))
}

// mwrsAddRingsideChairs places folding chairs evenly around the perimeter facing the ring center.
func mwrsAddRingsideChairs(slots *[mwrsSlotCount]*mwrsSubmesh, radius float64, count int, avoidPlusZ bool, rng *mwrsRNG) {
	if count <= 0 {
		return
	}
	placed := 0
	totalSlots := count
	if avoidPlusZ {
		totalSlots = count + 2
	}
	for i := 0; i < totalSlots && placed < count; i++ {
		ang := (float64(i) / float64(totalSlots)) * 2.0 * math.Pi
		// Skip the +Z announcer/scorer table zone if occupied.
		if avoidPlusZ && math.Sin(ang) > 0.78 {
			continue
		}
		px := math.Cos(ang) * radius
		pz := math.Sin(ang) * radius
		yaw := math.Atan2(-px, -pz) + rng.rangeF(-0.08, 0.08)
		mwrsAddFoldingChair(slots, px, pz, yaw)
		placed++
	}
}

// mwrsAddFoldingChair builds a steel folding chair grounded at Y=0.
func mwrsAddFoldingChair(slots *[mwrsSlotCount]*mwrsSubmesh, cx, cz, yaw float64) {
	seatH := 0.45
	seatW := 0.44
	seatD := 0.42
	backH := 0.84

	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	toWorld := func(lx, lz float64) (float64, float64) {
		return cx + lx*cosY + lz*sinY, cz - lx*sinY + lz*cosY
	}

	// Seat pan.
	mwrsAddOrientedBox(slots[mwrsSlotTurnbuckle], cx, seatH, cz, seatW, 0.04, seatD, yaw)
	// Backrest panel.
	bx, bz := toWorld(0, -seatD*0.44)
	mwrsAddOrientedBox(slots[mwrsSlotTurnbuckle], bx, seatH+0.26, bz, seatW, 0.24, 0.035, yaw)

	// Four angled steel legs with rubber foot caps grounded cleanly at Y=0.
	legR := 0.013
	footH := 0.018
	for _, sx := range []float64{-1, 1} {
		// Front leg.
		fTopX, fTopZ := toWorld(sx*seatW*0.45, seatD*0.42)
		fBotX, fBotZ := toWorld(sx*seatW*0.47, seatD*0.48)
		mwrsAddCylinder(slots[mwrsSlotTurnbuckle], fBotX, 0, fBotZ, legR*1.15, footH, 6)
		mwrsAddTube(slots[mwrsSlotSteps],
			math3d.Vec3{X: float32(fBotX), Y: float32(footH), Z: float32(fBotZ)},
			math3d.Vec3{X: float32(fTopX), Y: float32(seatH), Z: float32(fTopZ)}, legR, 6)

		// Rear leg extending up to backrest frame.
		rBotX, rBotZ := toWorld(sx*seatW*0.47, -seatD*0.48)
		rTopX, rTopZ := toWorld(sx*seatW*0.45, -seatD*0.44)
		mwrsAddCylinder(slots[mwrsSlotTurnbuckle], rBotX, 0, rBotZ, legR*1.15, footH, 6)
		mwrsAddTube(slots[mwrsSlotSteps],
			math3d.Vec3{X: float32(rBotX), Y: float32(footH), Z: float32(rBotZ)},
			math3d.Vec3{X: float32(rTopX), Y: float32(backH), Z: float32(rTopZ)}, legR, 6)
	}
}

func mwrsRopeHeights(deckH float64, ropes int) []float64 {
	if ropes == 4 {
		return []float64{deckH + 0.40, deckH + 0.78, deckH + 1.16, deckH + 1.52}
	}
	return []float64{deckH + 0.46, deckH + 0.90, deckH + 1.34}
}

func mwrsRopeSlotForTier(tierIdx, ropes int) mwrsSlot {
	if ropes == 4 {
		switch tierIdx {
		case 0:
			return mwrsSlotRopeBlue
		case 1:
			return mwrsSlotRopeWhite
		case 2:
			return mwrsSlotRopeRed
		default:
			return mwrsSlotRopeWhite
		}
	}
	switch tierIdx {
	case 0:
		return mwrsSlotRopeBlue
	case 1:
		return mwrsSlotRopeWhite
	default:
		return mwrsSlotRopeRed
	}
}

// --- Geometry Primitives ---

func mwrsAddQuad(sub *mwrsSubmesh, p0, p1, p2, p3, n math3d.Vec3, uScale, vScale float32) {
	base := uint32(len(sub.positions))
	sub.positions = append(sub.positions, p0, p1, p2, p3)
	sub.normals = append(sub.normals, n, n, n, n)
	sub.uvs = append(sub.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: uScale, Y: 0},
		math3d.Vec2{X: uScale, Y: vScale},
		math3d.Vec2{X: 0, Y: vScale},
	)
	sub.indices = append(sub.indices, base, base+1, base+2, base, base+2, base+3)
}

func mwrsAddBox(sub *mwrsSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	fx0, fy0, fz0 := float32(x0), float32(y0), float32(z0)
	fx1, fy1, fz1 := float32(x1), float32(y1), float32(z1)
	dx, dy, dz := fx1-fx0, fy1-fy0, fz1-fz0

	// +Y top
	mwrsAddQuad(sub,
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
		math3d.Vec3{Y: 1}, dx, dz)
	// -Y bottom
	mwrsAddQuad(sub,
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
		math3d.Vec3{Y: -1}, dx, dz)
	// +Z front
	mwrsAddQuad(sub,
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
		math3d.Vec3{Z: 1}, dx, dy)
	// -Z back
	mwrsAddQuad(sub,
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
		math3d.Vec3{Z: -1}, dx, dy)
	// +X right
	mwrsAddQuad(sub,
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
		math3d.Vec3{X: 1}, dz, dy)
	// -X left
	mwrsAddQuad(sub,
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
		math3d.Vec3{X: -1}, dz, dy)
}

func mwrsAddOrientedBox(sub *mwrsSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)

	xf := func(lx, ly, lz float64) math3d.Vec3 {
		wx := cx + lx*cosY + lz*sinY
		wy := cy + ly
		wz := cz - lx*sinY + lz*cosY
		return math3d.Vec3{X: float32(wx), Y: float32(wy), Z: float32(wz)}
	}
	nf := func(nx, ny, nz float64) math3d.Vec3 {
		wx := nx*cosY + nz*sinY
		wz := -nx*sinY + nz*cosY
		return math3d.Vec3{X: float32(wx), Y: float32(ny), Z: float32(wz)}
	}

	dx, dy, dz := float32(sx), float32(sy), float32(sz)

	// +Y
	mwrsAddQuad(sub, xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), nf(0, 1, 0), dx, dz)
	// -Y
	mwrsAddQuad(sub, xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), nf(0, -1, 0), dx, dz)
	// +Z
	mwrsAddQuad(sub, xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), nf(0, 0, 1), dx, dy)
	// -Z
	mwrsAddQuad(sub, xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), nf(0, 0, -1), dx, dy)
	// +X
	mwrsAddQuad(sub, xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), nf(1, 0, 0), dz, dy)
	// -X
	mwrsAddQuad(sub, xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), nf(-1, 0, 0), dz, dy)
}

func mwrsAddCylinder(sub *mwrsSubmesh, cx, y0, cz, radius, height float64, segs int) {
	mwrsAddPrism(sub, cx, y0, cz, radius, height, segs, 0)
}

func mwrsAddPrism(sub *mwrsSubmesh, cx, y0, cz, radius, height float64, segs int, angleOffset float64) {
	if segs < 3 || radius <= 0 || height <= 0 {
		return
	}
	y1 := y0 + height

	// Side faces.
	for i := 0; i < segs; i++ {
		a0 := angleOffset + float64(i)*2.0*math.Pi/float64(segs)
		a1 := angleOffset + float64(i+1)*2.0*math.Pi/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		x0, z0 := cx+c0*radius, cz+s0*radius
		x1, z1 := cx+c1*radius, cz+s1*radius

		base := uint32(len(sub.positions))
		sub.positions = append(sub.positions,
			math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(z0)},
			math3d.Vec3{X: float32(x1), Y: float32(y0), Z: float32(z1)},
			math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(z1)},
			math3d.Vec3{X: float32(x0), Y: float32(y1), Z: float32(z0)},
		)
		n0 := math3d.Vec3{X: float32(c0), Y: 0, Z: float32(s0)}
		n1 := math3d.Vec3{X: float32(c1), Y: 0, Z: float32(s1)}
		sub.normals = append(sub.normals, n0, n1, n1, n0)

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		sub.uvs = append(sub.uvs,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(height)},
			math3d.Vec2{X: u0, Y: float32(height)},
		)
		sub.indices = append(sub.indices, base, base+2, base+1, base, base+3, base+2)
	}

	// Top cap (+Y).
	topCenter := uint32(len(sub.positions))
	sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
	sub.normals = append(sub.normals, math3d.Vec3{Y: 1})
	sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < segs; i++ {
		a := angleOffset + float64(i)*2.0*math.Pi/float64(segs)
		c, s := math.Cos(a), math.Sin(a)
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx + c*radius), Y: float32(y1), Z: float32(cz + s*radius)})
		sub.normals = append(sub.normals, math3d.Vec3{Y: 1})
		sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
	}
	for i := 0; i < segs; i++ {
		cur := topCenter + 1 + uint32(i)
		nxt := topCenter + 1 + uint32((i+1)%segs)
		sub.indices = append(sub.indices, topCenter, nxt, cur)
	}

	// Bottom cap (-Y).
	botCenter := uint32(len(sub.positions))
	sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
	sub.normals = append(sub.normals, math3d.Vec3{Y: -1})
	sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < segs; i++ {
		a := angleOffset + float64(i)*2.0*math.Pi/float64(segs)
		c, s := math.Cos(a), math.Sin(a)
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx + c*radius), Y: float32(y0), Z: float32(cz + s*radius)})
		sub.normals = append(sub.normals, math3d.Vec3{Y: -1})
		sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
	}
	for i := 0; i < segs; i++ {
		cur := botCenter + 1 + uint32(i)
		nxt := botCenter + 1 + uint32((i+1)%segs)
		sub.indices = append(sub.indices, botCenter, cur, nxt)
	}
}

func mwrsAddRingAnnulus(sub *mwrsSubmesh, cx, y, cz, innerR, outerR float64, segs int) {
	if segs < 3 || outerR <= innerR {
		return
	}
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		a := float64(i) * 2.0 * math.Pi / float64(segs)
		c, s := math.Cos(a), math.Sin(a)
		sub.positions = append(sub.positions,
			math3d.Vec3{X: float32(cx + c*innerR), Y: float32(y), Z: float32(cz + s*innerR)},
			math3d.Vec3{X: float32(cx + c*outerR), Y: float32(y), Z: float32(cz + s*outerR)},
		)
		sub.normals = append(sub.normals, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1})
		u := float32(i) / float32(segs)
		sub.uvs = append(sub.uvs, math3d.Vec2{X: u, Y: 0}, math3d.Vec2{X: u, Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sub.indices = append(sub.indices, i0, i2, i1, i1, i2, i3)
	}
}

func mwrsAddTube(sub *mwrsSubmesh, a, b math3d.Vec3, radius float64, segs int) {
	if segs < 3 || radius <= 0 {
		return
	}
	dx := float64(b.X - a.X)
	dy := float64(b.Y - a.Y)
	dz := float64(b.Z - a.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	tx, ty, tz := dx/length, dy/length, dz/length

	// Choose an orthogonal reference vector.
	upX, upY, upZ := 0.0, 1.0, 0.0
	if math.Abs(ty) > 0.92 {
		upX, upY, upZ = 1.0, 0.0, 0.0
	}
	// u = normalize(cross(up, t))
	ux := upY*tz - upZ*ty
	uy := upZ*tx - upX*tz
	uz := upX*ty - upY*tx
	uLen := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/uLen, uy/uLen, uz/uLen

	// v = cross(t, u)
	vx := ty*uz - tz*uy
	vy := tz*ux - tx*uz
	vz := tx*uy - ty*ux

	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ca*ux + sa*vx
		ny := ca*uy + sa*vy
		nz := ca*uz + sa*vz
		n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}

		p0 := math3d.Vec3{
			X: a.X + float32(nx*radius),
			Y: a.Y + float32(ny*radius),
			Z: a.Z + float32(nz*radius),
		}
		p1 := math3d.Vec3{
			X: b.X + float32(nx*radius),
			Y: b.Y + float32(ny*radius),
			Z: b.Z + float32(nz*radius),
		}
		sub.positions = append(sub.positions, p0, p1)
		sub.normals = append(sub.normals, n, n)
		u := float32(i) / float32(segs)
		sub.uvs = append(sub.uvs, math3d.Vec2{X: u, Y: 0}, math3d.Vec2{X: u, Y: float32(length)})
	}

	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sub.indices = append(sub.indices, i0, i1, i2, i1, i3, i2)
	}
}
