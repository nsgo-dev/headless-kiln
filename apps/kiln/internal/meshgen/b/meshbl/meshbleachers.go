package meshbl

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mblcDefaultPreset = "aluminum"
	mblcDefaultRows   = 5
	mblcDefaultLength = 8.0
	mblcDefaultSeed   = int64(1)

	mblcMinRows   = 3
	mblcMaxRows   = 12
	mblcMinLength = 2.0
	mblcMaxLength = 60.0
)

var MeshbleachersCommand = &clikit.Command{
	Name:    "meshbleachers",
	Summary: "Generate procedural modular bleachers, grandstands, gym seating, bucket terraces, and press-box stand GLBs",
	Define:  mblcBleachersDefine,
}

type mblcOptions struct {
	Preset string
	Rows   int
	Length float64
	Aisle  bool
	Roof   bool
	Rails  bool
	Color  string
	Seed   int64
}

type mblcReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Rows      int        `json:"rows"`
	Length    float64    `json:"length"`
	Aisle     bool       `json:"aisle"`
	Roof      bool       `json:"roof"`
	Rails     bool       `json:"rails"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mblcBleachersResult struct {
	clikit.Result
	mblcReport
}

func mblcBleachersDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		rows    int
		length  float64
		aisle   bool
		roof    bool
		rails   bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mblcDefaultPreset, "bleacher `style`: aluminum, grandstand, gym, bucket, wood, or pressbox")
	fs.IntVar(&rows, "rows", mblcDefaultRows, "number of seating `rows` (3..12)")
	fs.Float64Var(&length, "length", mblcDefaultLength, "overall bleacher `length` along X in meters (2..60)")
	fs.BoolVar(&aisle, "aisle", true, "include center stair aisle with non-slip treads and handrail")
	fs.BoolVar(&roof, "roof", false, "include overhead shade roof canopy")
	fs.BoolVar(&rails, "rails", true, "include rear and side safety guardrails")
	fs.StringVar(&color, "color", "", "primary seating/accent `color`: aluminum, wood, blue, red, or green (empty uses style default)")
	fs.Int64Var(&seed, "seed", mblcDefaultSeed, "deterministic PRNG `seed` for subtle structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bleachers takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bleachers needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "aluminum", "grandstand", "gym", "bucket", "wood", "pressbox":
		default:
			return clikit.Usagef("-style must be aluminum, grandstand, gym, bucket, wood, or pressbox, got %q", preset)
		}

		if rows < mblcMinRows || rows > mblcMaxRows {
			return clikit.Usagef("-rows must be in [%d, %d], got %d", mblcMinRows, mblcMaxRows, rows)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < mblcMinLength || length > mblcMaxLength {
			return clikit.Usagef("-length must be finite and in [%.1f, %.1f], got %v", mblcMinLength, mblcMaxLength, length)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "", "aluminum", "wood", "blue", "red", "green":
		default:
			return clikit.Usagef("-color must be aluminum, wood, blue, red, or green, got %q", color)
		}

		opts := mblcOptions{
			Preset: preset,
			Rows:   rows,
			Length: length,
			Aisle:  aisle,
			Roof:   roof,
			Rails:  rails,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mblcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mblcBleachersResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbleachers"},
			mblcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, rows=%d, length=%.2f, color=%s, aisle=%t, roof=%t, rails=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Rows, rep.Length, rep.Color, rep.Aisle, rep.Roof, rep.Rails, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mblcRNG struct {
	state uint64
}

func mblcNewRNG(seed int64) *mblcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mblcRNG{state: s}
}

func (r *mblcRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mblcRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mblcRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mblcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mblcMaterials struct {
	planks *mblcSubmesh
	frame  *mblcSubmesh
	treads *mblcSubmesh
	seats  *mblcSubmesh
	nosing *mblcSubmesh
	canopy *mblcSubmesh
	glass  *mblcSubmesh
}

type mblcPalette struct {
	colorName   string
	planksColor math3d.Vec4
	planksRough float32
	planksMetal float32
	frameColor  math3d.Vec4
	frameRough  float32
	frameMetal  float32
	treadsColor math3d.Vec4
	seatsColor  math3d.Vec4
	seatsRough  float32
	seatsMetal  float32
	nosingColor math3d.Vec4
	canopyColor math3d.Vec4
	canopyRough float32
	canopyMetal float32
	glassColor  math3d.Vec4
}

func mblcRGBA(r, g, b, a float32) math3d.Vec4 {
	return math3d.Vec4{X: r, Y: g, Z: b, W: a}
}

func mblcColorSwatch(name string) (math3d.Vec4, float32, float32) {
	switch name {
	case "wood":
		return mblcRGBA(0.66, 0.46, 0.27, 1.0), 0.58, 0.02
	case "blue":
		return mblcRGBA(0.12, 0.34, 0.66, 1.0), 0.38, 0.08
	case "red":
		return mblcRGBA(0.72, 0.16, 0.18, 1.0), 0.38, 0.08
	case "green":
		return mblcRGBA(0.15, 0.45, 0.27, 1.0), 0.40, 0.08
	default: // aluminum
		return mblcRGBA(0.76, 0.78, 0.81, 1.0), 0.34, 0.80
	}
}

func mblcPaletteFor(preset, colorOverride string) mblcPalette {
	resolvedColor := colorOverride
	if resolvedColor == "" {
		switch preset {
		case "gym", "wood":
			resolvedColor = "wood"
		case "grandstand", "bucket":
			resolvedColor = "blue"
		default: // aluminum, pressbox
			resolvedColor = "aluminum"
		}
	}

	swatch, swatchRough, swatchMetal := mblcColorSwatch(resolvedColor)

	p := mblcPalette{
		colorName:   resolvedColor,
		planksColor: mblcRGBA(0.76, 0.78, 0.81, 1.0),
		planksRough: 0.34,
		planksMetal: 0.80,
		frameColor:  mblcRGBA(0.56, 0.59, 0.62, 1.0),
		frameRough:  0.42,
		frameMetal:  0.82,
		treadsColor: mblcRGBA(0.20, 0.22, 0.24, 1.0),
		seatsColor:  swatch,
		seatsRough:  swatchRough,
		seatsMetal:  swatchMetal,
		nosingColor: mblcRGBA(0.90, 0.72, 0.09, 1.0),
		canopyColor: mblcRGBA(0.79, 0.82, 0.85, 1.0),
		canopyRough: 0.44,
		canopyMetal: 0.70,
		glassColor:  mblcRGBA(0.16, 0.29, 0.38, 1.0),
	}

	switch preset {
	case "aluminum":
		if colorOverride != "" {
			p.planksColor = swatch
			p.planksRough = swatchRough
			p.planksMetal = swatchMetal
		}
	case "grandstand":
		p.planksColor = mblcRGBA(0.64, 0.65, 0.66, 1.0) // architectural concrete deck
		p.planksRough = 0.84
		p.planksMetal = 0.04
		p.frameColor = mblcRGBA(0.32, 0.35, 0.39, 1.0) // structural painted steel
		p.frameRough = 0.46
		p.frameMetal = 0.78
	case "gym":
		if colorOverride == "" || colorOverride == "wood" {
			p.planksColor = mblcRGBA(0.76, 0.58, 0.36, 1.0) // varnished maple
			p.planksRough = 0.30
			p.planksMetal = 0.02
		} else {
			p.planksColor = swatch
			p.planksRough = swatchRough
			p.planksMetal = swatchMetal
		}
		p.frameColor = mblcRGBA(0.26, 0.29, 0.33, 1.0) // dark powder-coated undercarriage
		p.frameRough = 0.48
		p.frameMetal = 0.72
	case "bucket":
		p.planksColor = mblcRGBA(0.62, 0.63, 0.65, 1.0) // stepped stadium concrete
		p.planksRough = 0.86
		p.planksMetal = 0.03
		p.frameColor = mblcRGBA(0.34, 0.37, 0.41, 1.0)
		p.frameRough = 0.40
		p.frameMetal = 0.82
	case "wood":
		if colorOverride == "" || colorOverride == "wood" {
			p.planksColor = mblcRGBA(0.58, 0.41, 0.25, 1.0) // weathered rustic timber
			p.planksRough = 0.78
			p.planksMetal = 0.02
		} else {
			p.planksColor = swatch
			p.planksRough = swatchRough
			p.planksMetal = swatchMetal
		}
		p.frameColor = mblcRGBA(0.38, 0.26, 0.16, 1.0) // dark stained structural timber
		p.frameRough = 0.82
		p.frameMetal = 0.02
		p.canopyColor = mblcRGBA(0.64, 0.66, 0.68, 1.0) // corrugated barn tin
		p.canopyRough = 0.54
		p.canopyMetal = 0.66
	case "pressbox":
		if colorOverride != "" {
			p.seatsColor = swatch
			p.seatsRough = swatchRough
			p.seatsMetal = swatchMetal
		} else {
			p.seatsColor = mblcRGBA(0.14, 0.34, 0.62, 1.0)
			p.seatsRough = 0.42
			p.seatsMetal = 0.12
		}
		p.frameColor = mblcRGBA(0.38, 0.42, 0.46, 1.0)
		p.frameRough = 0.44
		p.frameMetal = 0.78
	}

	return p
}

type mblcTierSpec struct {
	rows       int
	length     float64
	rowRise    float64
	rowRun     float64
	baseHeight float64 // height of front walkway/deck above y=0
	firstSeatY float64 // height of row 0 seat top above baseHeight
	zFront     float64 // front edge of row 0
	zBack      float64 // rear edge of last row
	aisleWidth float64 // 0 when no aisle
}

func mblcTierRowZ(spec mblcTierSpec, row int) float64 {
	return spec.zFront + (float64(row)+0.5)*spec.rowRun
}

func mblcTierSeatY(spec mblcTierSpec, row int) float64 {
	return spec.baseHeight + spec.firstSeatY + float64(row)*spec.rowRise
}

func mblcTierFootY(spec mblcTierSpec, row int) float64 {
	if row == 0 {
		return spec.baseHeight
	}
	return spec.baseHeight + float64(row)*spec.rowRise
}

func mblcBuild(opts mblcOptions) (*scenemodel.Built, mblcReport, error) {
	if opts.Rows < mblcMinRows || opts.Rows > mblcMaxRows {
		return nil, mblcReport{}, fmt.Errorf("gen mesh bleachers: rows must be in [%d, %d], got %d", mblcMinRows, mblcMaxRows, opts.Rows)
	}
	if math.IsNaN(opts.Length) || math.IsInf(opts.Length, 0) || opts.Length < mblcMinLength || opts.Length > mblcMaxLength {
		return nil, mblcReport{}, fmt.Errorf("gen mesh bleachers: length must be in [%.1f, %.1f], got %v", mblcMinLength, mblcMaxLength, opts.Length)
	}

	pal := mblcPaletteFor(opts.Preset, opts.Color)
	mats := &mblcMaterials{
		planks: &mblcSubmesh{},
		frame:  &mblcSubmesh{},
		treads: &mblcSubmesh{},
		seats:  &mblcSubmesh{},
		nosing: &mblcSubmesh{},
		canopy: &mblcSubmesh{},
		glass:  &mblcSubmesh{},
	}
	rng := mblcNewRNG(opts.Seed)

	effectiveRoof := opts.Roof || opts.Preset == "grandstand"

	switch opts.Preset {
	case "aluminum":
		mblcBuildAluminum(opts, rng, mats, effectiveRoof)
	case "grandstand":
		mblcBuildGrandstand(opts, rng, mats, effectiveRoof)
	case "gym":
		mblcBuildGym(opts, rng, mats, effectiveRoof)
	case "bucket":
		mblcBuildBucket(opts, rng, mats, effectiveRoof)
	case "wood":
		mblcBuildWood(opts, rng, mats, effectiveRoof)
	case "pressbox":
		mblcBuildPressbox(opts, rng, mats, effectiveRoof)
	default:
		return nil, mblcReport{}, fmt.Errorf("gen mesh bleachers: unknown style %q", opts.Preset)
	}

	matDefs := []struct {
		sub *mblcSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.planks,
			mat: scenemodel.Material{
				Name:      "bleacher_planks",
				BaseColor: pal.planksColor,
				Roughness: pal.planksRough,
				Metallic:  pal.planksMetal,
			},
		},
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "bleacher_frame",
				BaseColor: pal.frameColor,
				Roughness: pal.frameRough,
				Metallic:  pal.frameMetal,
			},
		},
		{
			sub: mats.treads,
			mat: scenemodel.Material{
				Name:      "bleacher_treads",
				BaseColor: pal.treadsColor,
				Roughness: 0.68,
				Metallic:  0.55,
			},
		},
		{
			sub: mats.seats,
			mat: scenemodel.Material{
				Name:      "bleacher_seats",
				BaseColor: pal.seatsColor,
				Roughness: pal.seatsRough,
				Metallic:  pal.seatsMetal,
			},
		},
		{
			sub: mats.nosing,
			mat: scenemodel.Material{
				Name:      "bleacher_nosing",
				BaseColor: pal.nosingColor,
				Roughness: 0.48,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.canopy,
			mat: scenemodel.Material{
				Name:      "bleacher_canopy",
				BaseColor: pal.canopyColor,
				Roughness: pal.canopyRough,
				Metallic:  pal.canopyMetal,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "bleacher_glass",
				BaseColor: pal.glassColor,
				Roughness: 0.08,
				Metallic:  0.15,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bleachers")
	if err := root.AddChild(node); err != nil {
		return nil, mblcReport{}, fmt.Errorf("gen mesh bleachers: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bleachers": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bleachers",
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

	rep := mblcReport{
		Preset:    opts.Preset,
		Rows:      opts.Rows,
		Length:    opts.Length,
		Aisle:     opts.Aisle,
		Roof:      effectiveRoof,
		Rails:     opts.Rails,
		Color:     pal.colorName,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mblcCleanVec3(bMin),
		BoundsMax: mblcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mblcWriteGLB(outPath string, opts mblcOptions) (mblcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mblcReport{}, errors.New("gen mesh bleachers: output path is required")
	}

	built, rep, err := mblcBuild(opts)
	if err != nil {
		return mblcReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mblcReport{}, fmt.Errorf("gen mesh bleachers: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mblcReport{}, fmt.Errorf("gen mesh bleachers: mkdir: %w", err)
	}
	if err := mblcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mblcReport{}, fmt.Errorf("gen mesh bleachers: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mblcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbleachers-*.tmp")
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

func mblcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

// ---------------------------------------------------------------------------
// Preset builders
// ---------------------------------------------------------------------------

func mblcAisleWidth(length float64, aisle bool) float64 {
	if !aisle {
		return 0
	}
	w := 1.15
	if length < 3.6 {
		w = length * 0.28
	}
	if w < 0.72 {
		w = 0.72
	}
	return w
}

func mblcSpanSegments(length, aisleW float64) [][2]float64 {
	half := length * 0.5
	if aisleW <= 0 {
		return [][2]float64{{-half, half}}
	}
	ah := aisleW * 0.5
	return [][2]float64{
		{-half, -ah},
		{ah, half},
	}
}

func mblcBuildAluminum(opts mblcOptions, rng *mblcRNG, mats *mblcMaterials, hasRoof bool) {
	depth := float64(opts.Rows) * 0.62
	spec := mblcTierSpec{
		rows:       opts.Rows,
		length:     opts.Length,
		rowRise:    0.24,
		rowRun:     0.62,
		baseHeight: 0.0,
		firstSeatY: 0.44,
		zFront:     -depth * 0.5,
		zBack:      depth * 0.5,
		aisleWidth: mblcAisleWidth(opts.Length, opts.Aisle),
	}

	spans := mblcSpanSegments(spec.length, spec.aisleWidth)

	// Seat planks, footboards, and riser kickplates.
	for r := 0; r < spec.rows; r++ {
		zCenter := mblcTierRowZ(spec, r)
		seatTop := mblcTierSeatY(spec, r)
		footTop := mblcTierFootY(spec, r)

		for _, sp := range spans {
			x0, x1 := sp[0], sp[1]
			// Extruded anodized aluminum seat plank with folded edge lips.
			plankDepth := 0.26
			plankThick := 0.042
			zSeat0 := zCenter + 0.06
			zSeat1 := zSeat0 + plankDepth
			mblcAddBox(mats.planks, x0, seatTop-plankThick, zSeat0, x1, seatTop, zSeat1)
			mblcAddBox(mats.planks, x0, seatTop-plankThick-0.018, zSeat0, x1, seatTop-plankThick, zSeat0+0.016)
			mblcAddBox(mats.planks, x0, seatTop-plankThick-0.018, zSeat1-0.016, x1, seatTop-plankThick, zSeat1)

			// End caps for crisp close-up silhouette.
			mblcAddBox(mats.frame, x0-0.012, seatTop-plankThick-0.014, zSeat0-0.004, x0, seatTop+0.004, zSeat1+0.004)
			mblcAddBox(mats.frame, x1, seatTop-plankThick-0.014, zSeat0-0.004, x1+0.012, seatTop+0.004, zSeat1+0.004)

			// Double-width aluminum footboard on rows 1..rows-1.
			if r > 0 {
				fbZ0 := zCenter - 0.28
				fbZ1 := zCenter + 0.04
				mblcAddBox(mats.planks, x0, footTop-0.032, fbZ0, x1, footTop, fbZ0+0.15)
				mblcAddBox(mats.planks, x0, footTop-0.032, fbZ1-0.15, x1, footTop, fbZ1)
				// Vertical riser closure plate for safety on upper rows.
				if r >= 2 {
					mblcAddBox(mats.planks, x0, footTop-spec.rowRise+0.02, fbZ0-0.018, x1, footTop-0.01, fbZ0)
				}
			}
		}
	}

	// Galvanized steel A-frame understructure.
	mblcAddAFrameUnderstructure(spec, rng, mats.frame, mats.treads, false)

	// Center aisle with non-slip stair treads, yellow nosing, and handrail.
	if opts.Aisle {
		mblcAddCenterAisle(spec, mats, true)
	}

	// Rear and side chain-link-style guardrails.
	if opts.Rails {
		mblcAddGuardrails(spec, mats.frame, "chainlink")
	}

	// Optional overhead shade canopy.
	if hasRoof {
		mblcAddCantileverCanopy(spec, mats, false)
	}
}

func mblcBuildGrandstand(opts mblcOptions, rng *mblcRNG, mats *mblcMaterials, hasRoof bool) {
	depth := float64(opts.Rows)*0.82 + 0.90 // extra front concourse walkway
	spec := mblcTierSpec{
		rows:       opts.Rows,
		length:     opts.Length,
		rowRise:    0.36,
		rowRun:     0.82,
		baseHeight: 0.60,
		firstSeatY: 0.44,
		zFront:     -depth*0.5 + 0.90,
		zBack:      depth * 0.5,
		aisleWidth: mblcAisleWidth(opts.Length, opts.Aisle),
	}

	halfL := spec.length * 0.5
	frontEdgeZ := -depth * 0.5

	// Concrete concourse podium resting cleanly on y=0.
	mblcAddBox(mats.planks, -halfL, 0.0, frontEdgeZ, halfL, spec.baseHeight, spec.zBack)
	// Front architectural reveal band.
	mblcAddBox(mats.frame, -halfL-0.02, spec.baseHeight-0.12, frontEdgeZ-0.02, halfL+0.02, spec.baseHeight+0.02, frontEdgeZ+0.04)
	// Concourse walkway non-slip surface.
	mblcAddBox(mats.treads, -halfL+0.05, spec.baseHeight, frontEdgeZ+0.05, halfL-0.05, spec.baseHeight+0.02, spec.zFront)

	// Front entry stair block to concourse podium.
	entryW := 1.4
	if entryW > spec.length*0.4 {
		entryW = spec.length * 0.4
	}
	entrySteps := 3
	for s := 0; s < entrySteps; s++ {
		sy0 := float64(s) * (spec.baseHeight / float64(entrySteps))
		sy1 := float64(s+1) * (spec.baseHeight / float64(entrySteps))
		sz0 := frontEdgeZ - float64(entrySteps-s)*0.30
		sz1 := frontEdgeZ - float64(entrySteps-s-1)*0.30
		mblcAddBox(mats.planks, -entryW*0.5, 0.0, sz0, entryW*0.5, sy1, sz1)
		mblcAddBox(mats.treads, -entryW*0.5+0.03, sy1, sz0+0.02, entryW*0.5-0.03, sy1+0.016, sz1-0.01)
		mblcAddBox(mats.nosing, -entryW*0.5+0.03, sy1+0.002, sz0, entryW*0.5-0.03, sy1+0.02, sz0+0.035)
		_ = sy0
	}

	// Stepped concrete riser deck for all rows.
	spans := mblcSpanSegments(spec.length, spec.aisleWidth)
	for r := 0; r < spec.rows; r++ {
		stepY0 := spec.baseHeight + float64(r)*spec.rowRise
		stepY1 := spec.baseHeight + float64(r+1)*spec.rowRise
		z0 := spec.zFront + float64(r)*spec.rowRun
		z1 := spec.zBack
		mblcAddBox(mats.planks, -halfL, stepY0, z0, halfL, stepY1, z1)

		// Team-colored molded grandstand bench seating with backrest on each riser.
		seatBaseY := stepY1
		zSeat := z0 + spec.rowRun*0.56
		for _, sp := range spans {
			x0, x1 := sp[0]+0.04, sp[1]-0.04
			if x1 <= x0 {
				continue
			}
			// Seat pan + molded backrest.
			mblcAddBox(mats.seats, x0, seatBaseY+0.36, zSeat-0.16, x1, seatBaseY+0.43, zSeat+0.16)
			mblcAddBox(mats.seats, x0, seatBaseY+0.43, zSeat+0.12, x1, seatBaseY+0.72, zSeat+0.19)
			// Steel seat stanchions every ~1.2m.
			nLegs := int(math.Max(2, math.Ceil((x1-x0)/1.2)+1))
			for i := 0; i < nLegs; i++ {
				t := float64(i) / float64(nLegs-1)
				lx := x0 + 0.08 + t*(x1-x0-0.16)
				mblcAddBox(mats.frame, lx-0.025, seatBaseY, zSeat-0.05, lx+0.025, seatBaseY+0.37, zSeat+0.05)
			}
		}
	}

	// Rear structural buttress piers anchored to y=0.
	nPiers := int(math.Max(3, math.Round(spec.length/3.2)+1))
	topDeckY := spec.baseHeight + float64(spec.rows)*spec.rowRise
	for i := 0; i < nPiers; i++ {
		t := float64(i) / float64(nPiers-1)
		px := -halfL + 0.25 + t*(spec.length-0.50)
		mblcAddBox(mats.frame, px-0.14, 0.0, spec.zBack-0.05, px+0.14, topDeckY, spec.zBack+0.28)
	}

	// Center aisle stairs with non-slip treads and yellow nosing.
	if opts.Aisle {
		mblcAddCenterAisle(spec, mats, true)
	}

	// Guardrails around podium front, sides, and rear.
	if opts.Rails {
		mblcAddGuardrails(spec, mats.frame, "stadium")
		// Front concourse barrier leaving opening for entry stairs.
		mblcAddRailSegment(mats.frame, -halfL+0.05, frontEdgeZ+0.06, -entryW*0.5-0.05, frontEdgeZ+0.06, spec.baseHeight, 0.95)
		mblcAddRailSegment(mats.frame, entryW*0.5+0.05, frontEdgeZ+0.06, halfL-0.05, frontEdgeZ+0.06, spec.baseHeight, 0.95)
	}

	// Cantilevered steel roof canopy with team fascia.
	if hasRoof {
		mblcAddCantileverCanopy(spec, mats, true)
	}

	// Integrated upper press box perched behind the top row.
	mblcAddPressBooth(spec, rng, mats, 0.42, 2.25)
}

func mblcBuildGym(opts mblcOptions, rng *mblcRNG, mats *mblcMaterials, hasRoof bool) {
	depth := float64(opts.Rows) * 0.58
	spec := mblcTierSpec{
		rows:       opts.Rows,
		length:     opts.Length,
		rowRise:    0.26,
		rowRun:     0.58,
		baseHeight: 0.0,
		firstSeatY: 0.42,
		zFront:     -depth * 0.5,
		zBack:      depth * 0.5,
		aisleWidth: mblcAisleWidth(opts.Length, opts.Aisle),
	}

	halfL := spec.length * 0.5
	spans := mblcSpanSegments(spec.length, spec.aisleWidth)

	// Telescopic wooden rows with varnished maple seat planks, footboards, and front skirt boards.
	for r := 0; r < spec.rows; r++ {
		z0 := spec.zFront + float64(r)*spec.rowRun
		zCenter := mblcTierRowZ(spec, r)
		seatTop := mblcTierSeatY(spec, r)
		footTop := mblcTierFootY(spec, r)

		// Continuous front telescopic skirt board closing off the row front.
		skirtBottom := footTop
		if r == 0 {
			skirtBottom = 0.08 // clearance above gym floor for rolling casters
		}
		mblcAddBox(mats.planks, -halfL, skirtBottom, z0, halfL, seatTop-0.04, z0+0.032)

		// Recessed kick-strip trim on front skirt.
		mblcAddBox(mats.frame, -halfL+0.04, skirtBottom+0.015, z0-0.008, halfL-0.04, skirtBottom+0.055, z0+0.004)

		for _, sp := range spans {
			x0, x1 := sp[0], sp[1]
			// Varnished maple seat plank with subtle bevel lip.
			plankJitter := rng.rangeF(-0.002, 0.002)
			mblcAddBox(mats.planks, x0, seatTop-0.042, zCenter-0.04+plankJitter, x1, seatTop, zCenter+0.24+plankJitter)
			// Matching footboard deck.
			if r > 0 {
				mblcAddBox(mats.planks, x0, footTop-0.032, z0+0.02, x1, footTop, zCenter-0.02)
			}
		}
	}

	// Rear vertical enclosure panel so the telescopic stack looks solid from behind.
	topSeatY := mblcTierSeatY(spec, spec.rows-1)
	mblcAddBox(mats.planks, -halfL, 0.08, spec.zBack-0.035, halfL, topSeatY, spec.zBack)

	// Retractable undercarriage frames and floor-contacting wheel casters resting on y=0.
	nCarriages := int(math.Max(3, math.Round(spec.length/1.75)+1))
	for i := 0; i < nCarriages; i++ {
		t := float64(i) / float64(nCarriages-1)
		cx := -halfL + 0.22 + t*(spec.length-0.44)

		// Horizontal steel carriage rail at y=0.08..0.14.
		mblcAddBox(mats.frame, cx-0.03, 0.08, spec.zFront+0.06, cx+0.03, 0.14, spec.zBack-0.06)

		// Vertical steel columns under each tier.
		for r := 0; r < spec.rows; r++ {
			rz := mblcTierRowZ(spec, r)
			sy := mblcTierSeatY(spec, r)
			mblcAddBox(mats.frame, cx-0.022, 0.12, rz-0.022, cx+0.022, sy-0.04, rz+0.022)

			// Caster fork and rubber wheel touching y=0 every row.
			wheelRadius := 0.042
			wheelWidth := 0.028
			mblcAddCylinderX(mats.treads, cx-wheelWidth*0.5, cx+wheelWidth*0.5, wheelRadius, rz, wheelRadius, 10)
			mblcAddBox(mats.frame, cx-0.026, wheelRadius, rz-0.024, cx-0.016, 0.09, rz+0.024)
			mblcAddBox(mats.frame, cx+0.016, wheelRadius, rz-0.024, cx+0.026, 0.09, rz+0.024)
		}

		// Diagonal scissor brace.
		mblcAddOrientedBeam(mats.frame,
			math3d.Vec3{X: float32(cx), Y: 0.14, Z: float32(spec.zFront + 0.12)},
			math3d.Vec3{X: float32(cx), Y: float32(topSeatY - 0.10), Z: float32(spec.zBack - 0.10)},
			0.035, 0.035,
		)
	}

	if opts.Aisle {
		mblcAddCenterAisle(spec, mats, true)
	}

	if opts.Rails {
		mblcAddGuardrails(spec, mats.frame, "gym")
	}

	if hasRoof {
		mblcAddCantileverCanopy(spec, mats, false)
	}
}

func mblcBuildBucket(opts mblcOptions, rng *mblcRNG, mats *mblcMaterials, hasRoof bool) {
	depth := float64(opts.Rows) * 0.80
	spec := mblcTierSpec{
		rows:       opts.Rows,
		length:     opts.Length,
		rowRise:    0.34,
		rowRun:     0.80,
		baseHeight: 0.18,
		firstSeatY: 0.44,
		zFront:     -depth * 0.5,
		zBack:      depth * 0.5,
		aisleWidth: mblcAisleWidth(opts.Length, opts.Aisle),
	}

	halfL := spec.length * 0.5
	spans := mblcSpanSegments(spec.length, spec.aisleWidth)

	// Stepped stadium concrete terrace base resting cleanly on y=0.
	mblcAddBox(mats.planks, -halfL, 0.0, spec.zFront, halfL, spec.baseHeight, spec.zBack)
	for r := 0; r < spec.rows; r++ {
		stepY0 := spec.baseHeight + float64(r)*spec.rowRise
		stepY1 := spec.baseHeight + float64(r+1)*spec.rowRise
		z0 := spec.zFront + float64(r)*spec.rowRun
		mblcAddBox(mats.planks, -halfL, stepY0, z0, halfL, stepY1, spec.zBack)
		// Subtle non-slip walkway strip in front of each row of bucket seats.
		mblcAddBox(mats.treads, -halfL+0.04, stepY1, z0+0.03, halfL-0.04, stepY1+0.012, z0+0.34)
	}

	// Molded folding bucket seats across each row.
	seatPitch := 0.52
	for r := 0; r < spec.rows; r++ {
		deckY := spec.baseHeight + float64(r+1)*spec.rowRise
		zSeat := spec.zFront + float64(r)*spec.rowRun + 0.54

		for _, sp := range spans {
			spanLen := sp[1] - sp[0] - 0.12
			if spanLen < 0.42 {
				continue
			}
			count := int(math.Floor(spanLen / seatPitch))
			if count < 1 {
				count = 1
			}
			actualPitch := spanLen / float64(count)
			startX := sp[0] + 0.06 + actualPitch*0.5

			for i := 0; i < count; i++ {
				sx := startX + float64(i)*actualPitch
				seatW := math.Min(0.44, actualPitch-0.06)
				halfW := seatW * 0.5

				// Steel mounting stanchion bolted to the riser.
				mblcAddBox(mats.frame, sx-0.03, deckY, zSeat-0.04, sx+0.03, deckY+0.36, zSeat+0.06)
				mblcAddBox(mats.frame, sx-0.07, deckY, zSeat-0.08, sx+0.07, deckY+0.025, zSeat+0.08)

				// Occasional slightly folded-up seat pan driven by deterministic seed.
				folded := rng.float64() < 0.22
				if folded {
					// Folded-up seat pan tilted near vertical.
					mblcAddBox(mats.seats, sx-halfW, deckY+0.34, zSeat+0.04, sx+halfW, deckY+0.64, zSeat+0.11)
				} else {
					// Deployed ergonomic bucket seat pan with front waterfall lip.
					mblcAddBox(mats.seats, sx-halfW, deckY+0.34, zSeat-0.18, sx+halfW, deckY+0.40, zSeat+0.14)
					mblcAddBox(mats.seats, sx-halfW, deckY+0.30, zSeat-0.21, sx+halfW, deckY+0.38, zSeat-0.16)
				}

				// Contoured high backrest shell with side bolsters.
				mblcAddBox(mats.seats, sx-halfW, deckY+0.38, zSeat+0.12, sx+halfW, deckY+0.80, zSeat+0.18)
				mblcAddBox(mats.seats, sx-halfW-0.015, deckY+0.42, zSeat+0.07, sx-halfW+0.03, deckY+0.76, zSeat+0.16)
				mblcAddBox(mats.seats, sx+halfW-0.03, deckY+0.42, zSeat+0.07, sx+halfW+0.015, deckY+0.76, zSeat+0.16)

				// Shared armrest stanchion between seats.
				if i < count-1 {
					ax := sx + actualPitch*0.5
					mblcAddBox(mats.frame, ax-0.022, deckY+0.36, zSeat-0.10, ax+0.022, deckY+0.55, zSeat+0.12)
					mblcAddBox(mats.frame, ax-0.03, deckY+0.54, zSeat-0.14, ax+0.03, deckY+0.58, zSeat+0.12)
				}
			}
		}
	}

	if opts.Aisle {
		mblcAddCenterAisle(spec, mats, true)
	}

	if opts.Rails {
		mblcAddGuardrails(spec, mats.frame, "stadium")
	}

	if hasRoof {
		mblcAddCantileverCanopy(spec, mats, true)
	}
}

func mblcBuildWood(opts mblcOptions, rng *mblcRNG, mats *mblcMaterials, hasRoof bool) {
	depth := float64(opts.Rows) * 0.68
	spec := mblcTierSpec{
		rows:       opts.Rows,
		length:     opts.Length,
		rowRise:    0.30,
		rowRun:     0.68,
		baseHeight: 0.0,
		firstSeatY: 0.46,
		zFront:     -depth * 0.5,
		zBack:      depth * 0.5,
		aisleWidth: mblcAisleWidth(opts.Length, opts.Aisle),
	}

	spans := mblcSpanSegments(spec.length, spec.aisleWidth)

	// Heavy rough-sawn timber seat planks and footboard planks.
	for r := 0; r < spec.rows; r++ {
		zCenter := mblcTierRowZ(spec, r)
		seatTop := mblcTierSeatY(spec, r)
		footTop := mblcTierFootY(spec, r)

		for _, sp := range spans {
			endVarL := rng.rangeF(-0.015, 0.015)
			endVarR := rng.rangeF(-0.015, 0.015)
			x0, x1 := sp[0]+endVarL, sp[1]+endVarR

			// Two-by-ten timber seat plank.
			mblcAddBox(mats.planks, x0, seatTop-0.055, zCenter+0.04, x1, seatTop, zCenter+0.32)

			// Twin timber footboard planks on rows 1..rows-1.
			if r > 0 {
				mblcAddBox(mats.planks, x0, footTop-0.048, zCenter-0.30, x1, footTop, zCenter-0.14)
				mblcAddBox(mats.planks, x0, footTop-0.048, zCenter-0.12, x1, footTop, zCenter+0.04)
			}
		}
	}

	// Timber A-frame trestle bents with iron gusset brackets.
	mblcAddAFrameUnderstructure(spec, rng, mats.frame, mats.treads, true)

	if opts.Aisle {
		mblcAddCenterAisle(spec, mats, true)
	}

	if opts.Rails {
		mblcAddGuardrails(spec, mats.frame, "wood")
	}

	if hasRoof {
		mblcAddCantileverCanopy(spec, mats, false)
	}
}

func mblcBuildPressbox(opts mblcOptions, rng *mblcRNG, mats *mblcMaterials, hasRoof bool) {
	depth := float64(opts.Rows)*0.68 + 0.85
	spec := mblcTierSpec{
		rows:       opts.Rows,
		length:     opts.Length,
		rowRise:    0.28,
		rowRun:     0.68,
		baseHeight: 1.20, // elevated above ground on steel piers
		firstSeatY: 0.44,
		zFront:     -depth*0.5 + 0.85,
		zBack:      depth * 0.5,
		aisleWidth: mblcAisleWidth(opts.Length, opts.Aisle),
	}

	halfL := spec.length * 0.5
	frontEdgeZ := -depth * 0.5

	// Elevated steel concourse deck frame and walkway.
	mblcAddBox(mats.frame, -halfL, spec.baseHeight-0.16, frontEdgeZ, halfL, spec.baseHeight-0.03, spec.zBack)
	mblcAddBox(mats.treads, -halfL+0.03, spec.baseHeight-0.03, frontEdgeZ+0.03, halfL-0.03, spec.baseHeight, spec.zFront)
	// Team-colored front fascia beam along elevated concourse.
	mblcAddBox(mats.seats, -halfL-0.02, spec.baseHeight-0.22, frontEdgeZ-0.03, halfL+0.02, spec.baseHeight+0.02, frontEdgeZ+0.03)

	// Grounded steel support columns with base plates at y=0 and cross-bracing.
	nCols := int(math.Max(3, math.Round(spec.length/2.6)+1))
	zCols := []float64{frontEdgeZ + 0.20, (frontEdgeZ + spec.zBack) * 0.5, spec.zBack - 0.20}
	colXs := make([]float64, nCols)
	for i := 0; i < nCols; i++ {
		t := float64(i) / float64(nCols-1)
		cx := -halfL + 0.22 + t*(spec.length-0.44)
		colXs[i] = cx
		for _, cz := range zCols {
			mblcAddBox(mats.frame, cx-0.08, 0.03, cz-0.08, cx+0.08, spec.baseHeight-0.14, cz+0.08)
			mblcAddBox(mats.treads, cx-0.14, 0.0, cz-0.14, cx+0.14, 0.03, cz+0.14)
		}
		// Longitudinal tie beam at base.
		mblcAddBox(mats.frame, cx-0.04, 0.14, zCols[0], cx+0.04, 0.22, zCols[2])
	}
	// X-bracing between adjacent support columns.
	for i := 0; i < nCols-1; i++ {
		for _, cz := range []float64{zCols[0], zCols[2]} {
			mblcAddOrientedBeam(mats.frame,
				math3d.Vec3{X: float32(colXs[i]), Y: 0.16, Z: float32(cz)},
				math3d.Vec3{X: float32(colXs[i+1]), Y: float32(spec.baseHeight - 0.18), Z: float32(cz)},
				0.035, 0.035,
			)
			mblcAddOrientedBeam(mats.frame,
				math3d.Vec3{X: float32(colXs[i+1]), Y: 0.16, Z: float32(cz)},
				math3d.Vec3{X: float32(colXs[i]), Y: float32(spec.baseHeight - 0.18), Z: float32(cz)},
				0.035, 0.035,
			)
		}
	}

	// Front entry staircase from y=0 up to the elevated concourse.
	stairW := 1.25
	if stairW > spec.length*0.35 {
		stairW = spec.length * 0.35
	}
	nSteps := 6
	stepRun := 0.28
	stepRise := spec.baseHeight / float64(nSteps)
	for s := 0; s < nSteps; s++ {
		sy := float64(s+1) * stepRise
		sz0 := frontEdgeZ - float64(nSteps-s)*stepRun
		sz1 := sz0 + stepRun
		mblcAddBox(mats.treads, -stairW*0.5, sy-0.04, sz0, stairW*0.5, sy, sz1)
		mblcAddBox(mats.nosing, -stairW*0.5, sy-0.015, sz0, stairW*0.5, sy+0.008, sz0+0.032)
	}
	// Entry stair stringers grounded on y=0.
	stairZBottom := frontEdgeZ - float64(nSteps)*stepRun
	for _, sx := range []float64{-stairW*0.5 - 0.04, stairW*0.5 + 0.04} {
		mblcAddOrientedBeam(mats.frame,
			math3d.Vec3{X: float32(sx), Y: 0.08, Z: float32(stairZBottom)},
			math3d.Vec3{X: float32(sx), Y: float32(spec.baseHeight - 0.06), Z: float32(frontEdgeZ)},
			0.06, 0.12,
		)
		mblcAddBox(mats.treads, sx-0.07, 0.0, stairZBottom-0.08, sx+0.07, 0.04, stairZBottom+0.08)
		// Entry stair handrails.
		mblcAddOrientedBeam(mats.frame,
			math3d.Vec3{X: float32(sx), Y: 0.92, Z: float32(stairZBottom)},
			math3d.Vec3{X: float32(sx), Y: float32(spec.baseHeight + 0.92), Z: float32(frontEdgeZ)},
			0.04, 0.04,
		)
		mblcAddBox(mats.frame, sx-0.02, 0.04, stairZBottom-0.02, sx+0.02, 0.92, stairZBottom+0.02)
	}

	// Tiered bleacher seating above the elevated deck.
	spans := mblcSpanSegments(spec.length, spec.aisleWidth)
	for r := 0; r < spec.rows; r++ {
		zCenter := mblcTierRowZ(spec, r)
		seatTop := mblcTierSeatY(spec, r)
		footTop := mblcTierFootY(spec, r)

		for _, sp := range spans {
			x0, x1 := sp[0], sp[1]
			mblcAddBox(mats.planks, x0, seatTop-0.045, zCenter+0.05, x1, seatTop, zCenter+0.33)
			if r > 0 {
				mblcAddBox(mats.planks, x0, footTop-0.035, zCenter-0.30, x1, footTop, zCenter+0.04)
				mblcAddBox(mats.frame, x0, footTop-spec.rowRise, zCenter-0.31, x1, footTop, zCenter-0.29)
			}
		}
	}

	// Stringers supporting the elevated seating tiers.
	for _, cx := range colXs {
		topY := mblcTierFootY(spec, spec.rows-1)
		mblcAddOrientedBeam(mats.frame,
			math3d.Vec3{X: float32(cx), Y: float32(spec.baseHeight), Z: float32(spec.zFront)},
			math3d.Vec3{X: float32(cx), Y: float32(topY), Z: float32(spec.zBack)},
			0.07, 0.14,
		)
		for r := 0; r < spec.rows; r++ {
			rz := mblcTierRowZ(spec, r)
			sy := mblcTierSeatY(spec, r)
			mblcAddBox(mats.frame, cx-0.03, spec.baseHeight-0.04, rz-0.03, cx+0.03, sy-0.04, rz+0.03)
		}
	}

	if opts.Aisle {
		mblcAddCenterAisle(spec, mats, true)
	}

	if opts.Rails {
		mblcAddGuardrails(spec, mats.frame, "stadium")
		mblcAddRailSegment(mats.frame, -halfL+0.05, frontEdgeZ+0.06, -stairW*0.5-0.08, frontEdgeZ+0.06, spec.baseHeight, 1.0)
		mblcAddRailSegment(mats.frame, stairW*0.5+0.08, frontEdgeZ+0.06, halfL-0.05, frontEdgeZ+0.06, spec.baseHeight, 1.0)
	}

	if hasRoof {
		mblcAddCantileverCanopy(spec, mats, true)
	}

	// Prominent steel-and-glass announcer press booth atop the rear deck.
	mblcAddPressBooth(spec, rng, mats, 0.72, 2.45)
}

// ---------------------------------------------------------------------------
// Shared structural sub-assemblies
// ---------------------------------------------------------------------------

func mblcAddAFrameUnderstructure(spec mblcTierSpec, rng *mblcRNG, frame, hardware *mblcSubmesh, timber bool) {
	halfL := spec.length * 0.5
	spacing := 1.85
	if timber {
		spacing = 1.65
	}
	nFrames := int(math.Max(2, math.Round(spec.length/spacing)+1))
	xs := make([]float64, nFrames)

	beamW := 0.055
	if timber {
		beamW = 0.095
	}

	for i := 0; i < nFrames; i++ {
		t := float64(i) / float64(nFrames-1)
		fx := -halfL + 0.18 + t*(spec.length-0.36)
		xs[i] = fx

		// Ground sill runner resting strictly on y=0.
		mblcAddBox(frame, fx-beamW*0.65, 0.0, spec.zFront+0.04, fx+beamW*0.65, beamW*0.9, spec.zBack-0.04)

		// Sloped main stringer beam under the tiers.
		topSeatY := mblcTierSeatY(spec, spec.rows-1)
		mblcAddOrientedBeam(frame,
			math3d.Vec3{X: float32(fx), Y: float32(spec.firstSeatY - 0.10), Z: float32(spec.zFront + 0.15)},
			math3d.Vec3{X: float32(fx), Y: float32(topSeatY - 0.10), Z: float32(spec.zBack - 0.10)},
			beamW, beamW*1.6,
		)

		// Vertical support posts under every row.
		for r := 0; r < spec.rows; r++ {
			rz := mblcTierRowZ(spec, r) + 0.14
			sy := mblcTierSeatY(spec, r)
			mblcAddBox(frame, fx-beamW*0.5, beamW*0.8, rz-beamW*0.5, fx+beamW*0.5, sy-0.04, rz+beamW*0.5)
			if timber {
				// Iron bolt gusset plate at seat joint.
				mblcAddBox(hardware, fx-beamW*0.65, sy-0.14, rz-beamW*0.65, fx+beamW*0.65, sy-0.05, rz+beamW*0.65)
			}
		}

		// Rear diagonal A-frame brace.
		if spec.rows >= 4 {
			mblcAddOrientedBeam(frame,
				math3d.Vec3{X: float32(fx), Y: float32(beamW), Z: float32(spec.zFront + spec.rowRun*1.2)},
				math3d.Vec3{X: float32(fx), Y: float32(topSeatY - 0.25), Z: float32(spec.zBack - 0.12)},
				beamW*0.75, beamW*0.75,
			)
		}
	}

	// Longitudinal horizontal tie bars and diagonal X-bracing between adjacent A-frames.
	topBackY := mblcTierSeatY(spec, spec.rows-1) - 0.18
	midBackY := topBackY * 0.52
	braceZ := spec.zBack - 0.14
	for i := 0; i < nFrames-1; i++ {
		x0, x1 := xs[i], xs[i+1]
		mblcAddBox(frame, x0, midBackY-0.025, braceZ-0.025, x1, midBackY+0.025, braceZ+0.025)
		// Alternate X-bracing bays cleanly.
		if i%2 == 0 || nFrames <= 3 {
			jitter := rng.rangeF(-0.01, 0.01)
			mblcAddOrientedBeam(frame,
				math3d.Vec3{X: float32(x0), Y: float32(beamW + 0.05), Z: float32(braceZ + jitter)},
				math3d.Vec3{X: float32(x1), Y: float32(topBackY), Z: float32(braceZ + jitter)},
				0.032, 0.032,
			)
			mblcAddOrientedBeam(frame,
				math3d.Vec3{X: float32(x1), Y: float32(beamW + 0.05), Z: float32(braceZ + jitter)},
				math3d.Vec3{X: float32(x0), Y: float32(topBackY), Z: float32(braceZ + jitter)},
				0.032, 0.032,
			)
		}
	}
}

func mblcAddCenterAisle(spec mblcTierSpec, mats *mblcMaterials, withHandrail bool) {
	ah := spec.aisleWidth * 0.5
	if ah <= 0 {
		return
	}

	// Two half-steps per tier for comfortable stadium stair geometry.
	subSteps := 2
	for r := 0; r < spec.rows; r++ {
		baseY := spec.baseHeight + float64(r)*spec.rowRise
		zStart := spec.zFront + float64(r)*spec.rowRun

		for s := 0; s < subSteps; s++ {
			stepY := baseY + float64(s+1)*(spec.rowRise/float64(subSteps))
			if r == 0 && s == 0 {
				stepY = spec.baseHeight + spec.rowRise*0.5
			}
			sz0 := zStart + float64(s)*(spec.rowRun/float64(subSteps))
			sz1 := zStart + float64(s+1)*(spec.rowRun/float64(subSteps))

			// Structural riser box under the tread.
			treadBottom := math.Max(spec.baseHeight, stepY-spec.rowRise*0.6)
			mblcAddBox(mats.frame, -ah+0.02, treadBottom, sz0+0.01, ah-0.02, stepY-0.02, sz1)
			// Non-slip dark stair tread.
			mblcAddBox(mats.treads, -ah+0.01, stepY-0.02, sz0, ah-0.01, stepY, sz1)
			// Safety yellow aisle nosing strip at the leading edge.
			mblcAddBox(mats.nosing, -ah+0.01, stepY-0.016, sz0-0.004, ah-0.01, stepY+0.006, sz0+0.038)
		}
	}

	// Side aisle stringer channels.
	topY := spec.baseHeight + float64(spec.rows)*spec.rowRise
	for _, sx := range []float64{-ah, ah} {
		mblcAddOrientedBeam(mats.frame,
			math3d.Vec3{X: float32(sx), Y: float32(spec.baseHeight + 0.06), Z: float32(spec.zFront)},
			math3d.Vec3{X: float32(sx), Y: float32(topY - 0.04), Z: float32(spec.zBack)},
			0.035, 0.10,
		)
	}

	// Center tubular steel handrail with vertical stanchions.
	if withHandrail {
		railH := 0.92
		yStart := spec.baseHeight + spec.rowRise*0.5 + railH
		yEnd := topY + railH
		mblcAddOrientedBeam(mats.frame,
			math3d.Vec3{X: 0, Y: float32(yStart), Z: float32(spec.zFront + 0.12)},
			math3d.Vec3{X: 0, Y: float32(yEnd), Z: float32(spec.zBack - 0.12)},
			0.044, 0.044,
		)
		// Mid rail for safety.
		mblcAddOrientedBeam(mats.frame,
			math3d.Vec3{X: 0, Y: float32(yStart - 0.36), Z: float32(spec.zFront + 0.12)},
			math3d.Vec3{X: 0, Y: float32(yEnd - 0.36), Z: float32(spec.zBack - 0.12)},
			0.028, 0.028,
		)
		// Vertical posts every 2 rows.
		for r := 0; r < spec.rows; r += 2 {
			pz := mblcTierRowZ(spec, r)
			py := spec.baseHeight + (float64(r)+0.5)*spec.rowRise
			mblcAddBox(mats.frame, -0.022, py, pz-0.022, 0.022, py+railH, pz+0.022)
		}
		// Final post at top row.
		topZ := spec.zBack - 0.14
		mblcAddBox(mats.frame, -0.022, topY-0.05, topZ-0.022, 0.022, topY+railH, topZ+0.022)
	}
}

func mblcAddGuardrails(spec mblcTierSpec, frame *mblcSubmesh, style string) {
	halfL := spec.length * 0.5
	railH := 1.05
	topDeckY := mblcTierSeatY(spec, spec.rows-1)
	if spec.baseHeight > 0 {
		topDeckY = spec.baseHeight + float64(spec.rows)*spec.rowRise
	}

	postW := 0.042
	if style == "wood" {
		postW = 0.085
	}

	// Rear guardrail along zBack.
	nRearPosts := int(math.Max(3, math.Round(spec.length/1.8)+1))
	for i := 0; i < nRearPosts; i++ {
		t := float64(i) / float64(nRearPosts-1)
		px := -halfL + 0.04 + t*(spec.length-0.08)
		mblcAddBox(frame, px-postW*0.5, topDeckY-0.08, spec.zBack-postW, px+postW*0.5, topDeckY+railH, spec.zBack)
	}
	// Rear horizontal rails (top, mid, lower).
	mblcAddBox(frame, -halfL, topDeckY+railH-0.04, spec.zBack-postW, halfL, topDeckY+railH, spec.zBack)
	mblcAddBox(frame, -halfL, topDeckY+railH*0.52-0.025, spec.zBack-postW*0.8, halfL, topDeckY+railH*0.52+0.025, spec.zBack-0.005)
	mblcAddBox(frame, -halfL, topDeckY+0.12, spec.zBack-postW*0.8, halfL, topDeckY+0.16, spec.zBack-0.005)

	// Vertical chain-link / picket infill bars along the rear guardrail.
	if style == "chainlink" || style == "stadium" {
		picketStep := 0.22
		if style == "stadium" {
			picketStep = 0.28
		}
		for x := -halfL + 0.14; x < halfL-0.10; x += picketStep {
			mblcAddBox(frame, x-0.008, topDeckY+0.14, spec.zBack-postW*0.65, x+0.008, topDeckY+railH-0.03, spec.zBack-postW*0.35)
		}
	}

	// Sloped left and right side guardrails starting from row 1 (or row 0 if elevated).
	startRow := 1
	if spec.baseHeight > 0.1 || style == "gym" {
		startRow = 0
	}
	z0 := spec.zFront + float64(startRow)*spec.rowRun + 0.06
	y0 := spec.baseHeight + float64(startRow)*spec.rowRise + 0.12
	z1 := spec.zBack - 0.02
	y1 := topDeckY

	for _, side := range []float64{-1, 1} {
		sx := side * (halfL - postW*0.5)
		// Top and mid sloped side rails.
		mblcAddOrientedBeam(frame,
			math3d.Vec3{X: float32(sx), Y: float32(y0 + railH), Z: float32(z0)},
			math3d.Vec3{X: float32(sx), Y: float32(y1 + railH), Z: float32(z1)},
			postW*0.9, postW*0.9,
		)
		mblcAddOrientedBeam(frame,
			math3d.Vec3{X: float32(sx), Y: float32(y0 + railH*0.52), Z: float32(z0)},
			math3d.Vec3{X: float32(sx), Y: float32(y1 + railH*0.52), Z: float32(z1)},
			postW*0.65, postW*0.65,
		)

		// Side vertical posts along the slope.
		nSidePosts := int(math.Max(2, math.Round(float64(spec.rows-startRow)/2.0)+1))
		for i := 0; i < nSidePosts; i++ {
			t := float64(i) / float64(nSidePosts-1)
			pz := z0 + t*(z1-z0)
			py := y0 + t*(y1-y0)
			mblcAddBox(frame, sx-postW*0.5, py-0.12, pz-postW*0.5, sx+postW*0.5, py+railH, pz+postW*0.5)
		}

		// Side picket infill bars for chainlink / stadium presets.
		if style == "chainlink" || style == "stadium" {
			nPickets := int(math.Max(4, math.Round((z1-z0)/0.26)))
			for i := 1; i < nPickets; i++ {
				t := float64(i) / float64(nPickets)
				pz := z0 + t*(z1-z0)
				py := y0 + t*(y1-y0)
				mblcAddBox(frame, sx-0.008, py+0.04, pz-0.008, sx+0.008, py+railH-0.03, pz+0.008)
			}
		}
	}
}

func mblcAddRailSegment(frame *mblcSubmesh, x0, z0, x1, z1, baseY, height float64) {
	if math.Abs(x1-x0) < 0.15 && math.Abs(z1-z0) < 0.15 {
		return
	}
	mblcAddOrientedBeam(frame,
		math3d.Vec3{X: float32(x0), Y: float32(baseY + height), Z: float32(z0)},
		math3d.Vec3{X: float32(x1), Y: float32(baseY + height), Z: float32(z1)},
		0.045, 0.045,
	)
	mblcAddOrientedBeam(frame,
		math3d.Vec3{X: float32(x0), Y: float32(baseY + height*0.5), Z: float32(z0)},
		math3d.Vec3{X: float32(x1), Y: float32(baseY + height*0.5), Z: float32(z1)},
		0.03, 0.03,
	)
	dist := math.Hypot(x1-x0, z1-z0)
	nPosts := int(math.Max(2, math.Round(dist/1.4)+1))
	for i := 0; i < nPosts; i++ {
		t := float64(i) / float64(nPosts-1)
		px := x0 + t*(x1-x0)
		pz := z0 + t*(z1-z0)
		mblcAddBox(frame, px-0.022, baseY, pz-0.022, px+0.022, baseY+height, pz+0.022)
	}
}

func mblcAddCantileverCanopy(spec mblcTierSpec, mats *mblcMaterials, withFascia bool) {
	halfL := spec.length*0.5 + 0.25
	topSeatY := mblcTierSeatY(spec, spec.rows-1)
	if spec.baseHeight > 0 {
		topSeatY = spec.baseHeight + float64(spec.rows)*spec.rowRise
	}
	rearRoofY := topSeatY + 2.45
	frontRoofY := rearRoofY + 0.55 // upward stadium cantilever pitch
	zRearCol := spec.zBack + 0.18
	zFrontTip := spec.zFront - 0.35

	// Rear steel columns grounded cleanly to y=0.
	nCols := int(math.Max(2, math.Round(spec.length/3.2)+1))
	for i := 0; i < nCols; i++ {
		t := float64(i) / float64(nCols-1)
		cx := -spec.length*0.5 + 0.25 + t*(spec.length-0.50)

		// Column shaft + base plate on y=0.
		mblcAddBox(mats.frame, cx-0.09, 0.03, zRearCol-0.09, cx+0.09, rearRoofY, zRearCol+0.09)
		mblcAddBox(mats.treads, cx-0.16, 0.0, zRearCol-0.16, cx+0.16, 0.03, zRearCol+0.16)

		// Cantilevered sloped roof rafter beam.
		mblcAddOrientedBeam(mats.frame,
			math3d.Vec3{X: float32(cx), Y: float32(rearRoofY - 0.08), Z: float32(zRearCol + 0.15)},
			math3d.Vec3{X: float32(cx), Y: float32(frontRoofY - 0.08), Z: float32(zFrontTip)},
			0.11, 0.18,
		)
		// Diagonal knee brace supporting the cantilever.
		mblcAddOrientedBeam(mats.frame,
			math3d.Vec3{X: float32(cx), Y: float32(rearRoofY - 1.15), Z: float32(zRearCol)},
			math3d.Vec3{X: float32(cx), Y: float32(rearRoofY + 0.08), Z: float32(zRearCol - 1.25)},
			0.075, 0.075,
		)
	}

	// Longitudinal purlins along the underside of the roof.
	nPurlins := 5
	for i := 0; i < nPurlins; i++ {
		t := float64(i) / float64(nPurlins-1)
		pz := zRearCol + t*(zFrontTip-zRearCol)
		py := rearRoofY + t*(frontRoofY-rearRoofY) - 0.06
		mblcAddBox(mats.frame, -halfL, py-0.05, pz-0.04, halfL, py+0.03, pz+0.04)
	}

	// Sloped corrugated roof deck panels.
	mblcAddSlopedSlab(mats.canopy, -halfL, halfL, zFrontTip, zRearCol+0.25, frontRoofY, rearRoofY, 0.06)

	// Corrugation ribs running front-to-back along the roof top.
	ribStep := 0.34
	for rx := -halfL + 0.15; rx <= halfL-0.15; rx += ribStep {
		mblcAddOrientedBeam(mats.canopy,
			math3d.Vec3{X: float32(rx), Y: float32(frontRoofY + 0.055), Z: float32(zFrontTip)},
			math3d.Vec3{X: float32(rx), Y: float32(rearRoofY + 0.055), Z: float32(zRearCol + 0.25)},
			0.05, 0.035,
		)
	}

	// Team-colored front roof fascia trim.
	if withFascia {
		mblcAddBox(mats.seats, -halfL-0.02, frontRoofY-0.22, zFrontTip-0.04, halfL+0.02, frontRoofY+0.08, zFrontTip+0.04)
	}
}

func mblcAddPressBooth(spec mblcTierSpec, rng *mblcRNG, mats *mblcMaterials, widthFrac, boothH float64) {
	boothW := math.Max(2.2, spec.length*widthFrac)
	if boothW > spec.length-0.4 {
		boothW = spec.length - 0.4
	}
	halfBW := boothW * 0.5
	boothD := 1.65

	topDeckY := mblcTierSeatY(spec, spec.rows-1)
	if spec.baseHeight > 0 {
		topDeckY = spec.baseHeight + float64(spec.rows)*spec.rowRise
	}
	floorY := topDeckY + 0.12
	zFront := spec.zBack - 0.15
	zBack := zFront + boothD

	// Steel support stilts extending down to y=0 under the rear of the press booth.
	nStilts := int(math.Max(2, math.Round(boothW/2.2)+1))
	for i := 0; i < nStilts; i++ {
		t := float64(i) / float64(nStilts-1)
		sx := -halfBW + 0.12 + t*(boothW-0.24)
		mblcAddBox(mats.frame, sx-0.08, 0.03, zBack-0.22, sx+0.08, floorY, zBack-0.06)
		mblcAddBox(mats.treads, sx-0.14, 0.0, zBack-0.28, sx+0.14, 0.03, zBack)
	}

	// Booth floor slab and rear/side structural walls.
	mblcAddBox(mats.frame, -halfBW-0.06, floorY-0.14, zFront-0.06, halfBW+0.06, floorY, zBack+0.06)
	// Lower front knee wall below panoramic windows.
	sillY := floorY + 0.92
	headY := floorY + boothH - 0.28
	mblcAddBox(mats.frame, -halfBW, floorY, zFront, halfBW, sillY, zFront+0.10)
	// Team-colored exterior accent band on front knee wall.
	mblcAddBox(mats.seats, -halfBW-0.02, floorY+0.12, zFront-0.02, halfBW+0.02, sillY-0.12, zFront+0.02)
	// Front header lintel above windows.
	mblcAddBox(mats.frame, -halfBW, headY, zFront, halfBW, floorY+boothH, zFront+0.12)

	// Rear solid wall.
	mblcAddBox(mats.frame, -halfBW, floorY, zBack-0.10, halfBW, floorY+boothH, zBack)

	// Left and right side walls with lower solid section and side viewing windows.
	for _, side := range []float64{-1, 1} {
		wx0 := side*halfBW - 0.05
		wx1 := side*halfBW + 0.05
		mblcAddBox(mats.frame, wx0, floorY, zFront, wx1, sillY, zBack)
		mblcAddBox(mats.frame, wx0, headY, zFront, wx1, floorY+boothH, zBack)
		mblcAddBox(mats.frame, wx0, sillY, zBack-0.38, wx1, headY, zBack)
		mblcAddBox(mats.frame, wx0, sillY, zFront, wx1, headY, zFront+0.16)
		// Side window pane.
		mblcAddBox(mats.glass, side*halfBW-0.015, sillY, zFront+0.16, side*halfBW+0.015, headY, zBack-0.38)
	}

	// Panoramic tinted front viewing glass with evenly spaced mullions.
	mblcAddBox(mats.glass, -halfBW+0.08, sillY, zFront+0.03, halfBW-0.08, headY, zFront+0.07)
	nBays := int(math.Max(2, math.Round(boothW/1.25)))
	for i := 0; i <= nBays; i++ {
		t := float64(i) / float64(nBays)
		mx := -halfBW + 0.06 + t*(boothW-0.12)
		mblcAddBox(mats.frame, mx-0.035, sillY, zFront-0.01, mx+0.035, headY, zFront+0.10)
	}
	// Exterior window sill ledge.
	mblcAddBox(mats.frame, -halfBW-0.04, sillY-0.04, zFront-0.08, halfBW+0.04, sillY+0.02, zFront+0.12)

	// Interior announcer desk visible through the glass.
	mblcAddBox(mats.planks, -halfBW+0.12, sillY-0.14, zFront+0.14, halfBW-0.12, sillY-0.08, zFront+0.68)

	// Overhanging corrugated booth roof.
	roofY := floorY + boothH
	mblcAddSlopedSlab(mats.canopy, -halfBW-0.20, halfBW+0.20, zFront-0.32, zBack+0.18, roofY+0.14, roofY, 0.09)
	mblcAddBox(mats.seats, -halfBW-0.21, roofY+0.02, zFront-0.34, halfBW+0.21, roofY+0.18, zFront-0.28)

	// Small rooftop broadcast antenna mast with deterministic offset.
	antX := rng.rangeF(-halfBW*0.35, halfBW*0.35)
	antZ := zBack - 0.35
	mblcAddBox(mats.frame, antX-0.025, roofY+0.06, antZ-0.025, antX+0.025, roofY+0.95, antZ+0.025)
	mblcAddBox(mats.frame, antX-0.22, roofY+0.78, antZ-0.015, antX+0.22, roofY+0.81, antZ+0.015)
}

// ---------------------------------------------------------------------------
// Low-level mesh primitive helpers
// ---------------------------------------------------------------------------

func mblcAddQuad(s *mblcSubmesh, v0, v1, v2, v3, n math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	base := uint32(len(s.positions))
	s.positions = append(s.positions, v0, v1, v2, v3)
	s.normals = append(s.normals, n, n, n, n)
	s.uvs = append(s.uvs, uv0, uv1, uv2, uv3)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func mblcAddBox(s *mblcSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}

	fx0, fy0, fz0 := float32(x0), float32(y0), float32(z0)
	fx1, fy1, fz1 := float32(x1), float32(y1), float32(z1)
	uX, uY, uZ := float32(x1-x0), float32(y1-y0), float32(z1-z0)

	// +Y top
	mblcAddQuad(s,
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uZ}, math3d.Vec2{X: 0, Y: uZ},
	)
	// -Y bottom
	mblcAddQuad(s,
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
		math3d.Vec3{X: 0, Y: -1, Z: 0},
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uZ}, math3d.Vec2{X: 0, Y: uZ},
	)
	// +Z back
	mblcAddQuad(s,
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uY}, math3d.Vec2{X: 0, Y: uY},
	)
	// -Z front
	mblcAddQuad(s,
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
		math3d.Vec3{X: 0, Y: 0, Z: -1},
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uY}, math3d.Vec2{X: 0, Y: uY},
	)
	// +X right
	mblcAddQuad(s,
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uZ, Y: 0}, math3d.Vec2{X: uZ, Y: uY}, math3d.Vec2{X: 0, Y: uY},
	)
	// -X left
	mblcAddQuad(s,
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
		math3d.Vec3{X: -1, Y: 0, Z: 0},
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uZ, Y: 0}, math3d.Vec2{X: uZ, Y: uY}, math3d.Vec2{X: 0, Y: uY},
	)
}

func mblcVecSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mblcVecAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mblcVecScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mblcVecCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mblcVecNorm(a math3d.Vec3) math3d.Vec3 {
	l := float32(math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z)))
	if l < 1e-6 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: a.X / l, Y: a.Y / l, Z: a.Z / l}
}

func mblcAddOrientedBeam(s *mblcSubmesh, a, b math3d.Vec3, w, h float64) {
	dir := mblcVecSub(b, a)
	length := float32(math.Sqrt(float64(dir.X*dir.X + dir.Y*dir.Y + dir.Z*dir.Z)))
	if length < 1e-5 {
		return
	}
	fwd := mblcVecScale(dir, 1.0/length)
	upRef := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(fwd.Y)) > 0.96 {
		upRef = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	right := mblcVecNorm(mblcVecCross(fwd, upRef))
	up := mblcVecNorm(mblcVecCross(right, fwd))

	hw := float32(w * 0.5)
	hh := float32(h * 0.5)

	corner := func(origin math3d.Vec3, sx, sy float32) math3d.Vec3 {
		return mblcVecAdd(origin, mblcVecAdd(mblcVecScale(right, sx), mblcVecScale(up, sy)))
	}

	a0 := corner(a, -hw, -hh)
	a1 := corner(a, hw, -hh)
	a2 := corner(a, hw, hh)
	a3 := corner(a, -hw, hh)

	b0 := corner(b, -hw, -hh)
	b1 := corner(b, hw, -hh)
	b2 := corner(b, hw, hh)
	b3 := corner(b, -hw, hh)

	negUp := mblcVecScale(up, -1)
	negRight := mblcVecScale(right, -1)
	negFwd := mblcVecScale(fwd, -1)

	fw := float32(w)
	fh := float32(h)

	// Top (+up)
	mblcAddQuad(s, a3, a2, b2, b3, up,
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: fw, Y: 0}, math3d.Vec2{X: fw, Y: length}, math3d.Vec2{X: 0, Y: length})
	// Bottom (-up)
	mblcAddQuad(s, a0, b0, b1, a1, negUp,
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 0, Y: length}, math3d.Vec2{X: fw, Y: length}, math3d.Vec2{X: fw, Y: 0})
	// Right (+right)
	mblcAddQuad(s, a1, b1, b2, a2, right,
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: length, Y: 0}, math3d.Vec2{X: length, Y: fh}, math3d.Vec2{X: 0, Y: fh})
	// Left (-right)
	mblcAddQuad(s, a0, a3, b3, b0, negRight,
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 0, Y: fh}, math3d.Vec2{X: length, Y: fh}, math3d.Vec2{X: length, Y: 0})
	// Start cap (-fwd)
	mblcAddQuad(s, a0, a1, a2, a3, negFwd,
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: fw, Y: 0}, math3d.Vec2{X: fw, Y: fh}, math3d.Vec2{X: 0, Y: fh})
	// End cap (+fwd)
	mblcAddQuad(s, b1, b0, b3, b2, fwd,
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: fw, Y: 0}, math3d.Vec2{X: fw, Y: fh}, math3d.Vec2{X: 0, Y: fh})
}

func mblcAddSlopedSlab(s *mblcSubmesh, x0, x1, zFront, zBack, yFront, yBack, thickness float64) {
	fx0, fx1 := float32(x0), float32(x1)
	zf, zb := float32(zFront), float32(zBack)
	yf, yb := float32(yFront), float32(yBack)
	th := float32(thickness)

	tf0 := math3d.Vec3{X: fx0, Y: yf, Z: zf}
	tf1 := math3d.Vec3{X: fx1, Y: yf, Z: zf}
	tb1 := math3d.Vec3{X: fx1, Y: yb, Z: zb}
	tb0 := math3d.Vec3{X: fx0, Y: yb, Z: zb}

	bf0 := math3d.Vec3{X: fx0, Y: yf - th, Z: zf}
	bf1 := math3d.Vec3{X: fx1, Y: yf - th, Z: zf}
	bb1 := math3d.Vec3{X: fx1, Y: yb - th, Z: zb}
	bb0 := math3d.Vec3{X: fx0, Y: yb - th, Z: zb}

	nTop := mblcVecNorm(mblcVecCross(mblcVecSub(tb0, tf0), mblcVecSub(tf1, tf0)))
	if nTop.Y < 0 {
		nTop = mblcVecScale(nTop, -1)
	}
	nBot := mblcVecScale(nTop, -1)

	uX := float32(x1 - x0)
	uZ := float32(math.Hypot(zBack-zFront, yBack-yFront))

	// Top face
	mblcAddQuad(s, tb0, tb1, tf1, tf0, nTop,
		math3d.Vec2{X: 0, Y: uZ}, math3d.Vec2{X: uX, Y: uZ}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: 0, Y: 0})
	// Bottom face
	mblcAddQuad(s, bf0, bf1, bb1, bb0, nBot,
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uZ}, math3d.Vec2{X: 0, Y: uZ})
	// Front edge (-Z)
	mblcAddQuad(s, bf1, bf0, tf0, tf1, math3d.Vec3{X: 0, Y: 0, Z: -1},
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: th}, math3d.Vec2{X: 0, Y: th})
	// Back edge (+Z)
	mblcAddQuad(s, bb0, bb1, tb1, tb0, math3d.Vec3{X: 0, Y: 0, Z: 1},
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: th}, math3d.Vec2{X: 0, Y: th})
	// Right edge (+X)
	mblcAddQuad(s, bb1, bf1, tf1, tb1, math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uZ, Y: 0}, math3d.Vec2{X: uZ, Y: th}, math3d.Vec2{X: 0, Y: th})
	// Left edge (-X)
	mblcAddQuad(s, bf0, bb0, tb0, tf0, math3d.Vec3{X: -1, Y: 0, Z: 0},
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uZ, Y: 0}, math3d.Vec2{X: uZ, Y: th}, math3d.Vec2{X: 0, Y: th})
}

func mblcAddCylinderX(s *mblcSubmesh, x0, x1, cy, cz, radius float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	fx0, fx1 := float32(x0), float32(x1)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		y0 := float32(cy + radius*s0)
		z0 := float32(cz + radius*c0)
		y1 := float32(cy + radius*s1)
		z1 := float32(cz + radius*c1)

		nMid := mblcVecNorm(math3d.Vec3{X: 0, Y: float32(s0 + s1), Z: float32(c0 + c1)})
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		mblcAddQuad(s,
			math3d.Vec3{X: fx0, Y: y0, Z: z0},
			math3d.Vec3{X: fx1, Y: y0, Z: z0},
			math3d.Vec3{X: fx1, Y: y1, Z: z1},
			math3d.Vec3{X: fx0, Y: y1, Z: z1},
			nMid,
			math3d.Vec2{X: 0, Y: u0}, math3d.Vec2{X: float32(x1 - x0), Y: u0},
			math3d.Vec2{X: float32(x1 - x0), Y: u1}, math3d.Vec2{X: 0, Y: u1},
		)

		// Side caps as triangles.
		base := uint32(len(s.positions))
		s.positions = append(s.positions,
			math3d.Vec3{X: fx0, Y: float32(cy), Z: float32(cz)},
			math3d.Vec3{X: fx0, Y: y1, Z: z1},
			math3d.Vec3{X: fx0, Y: y0, Z: z0},
		)
		nL := math3d.Vec3{X: -1, Y: 0, Z: 0}
		s.normals = append(s.normals, nL, nL, nL)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)}, math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)})
		s.indices = append(s.indices, base, base+2, base+1)

		base = uint32(len(s.positions))
		s.positions = append(s.positions,
			math3d.Vec3{X: fx1, Y: float32(cy), Z: float32(cz)},
			math3d.Vec3{X: fx1, Y: y0, Z: z0},
			math3d.Vec3{X: fx1, Y: y1, Z: z1},
		)
		nR := math3d.Vec3{X: 1, Y: 0, Z: 0}
		s.normals = append(s.normals, nR, nR, nR)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)}, math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)})
		s.indices = append(s.indices, base, base+2, base+1)
	}
}
