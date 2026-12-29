package meshab

import (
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

const (
	mabcDefaultPreset  = "suanpan"
	mabcDefaultScale   = 1.0
	mabcDefaultColumns = 13
	mabcDefaultValue   = 12345
	mabcDefaultSeed    = int64(1)

	mabcMinColumns = 7
	mabcMaxColumns = 15
)

var MeshabacusCommand = &clikit.Command{
	Name:    "meshabacus",
	Summary: "Generate procedural historical, school, and merchant counting abacus prop GLBs (suanpan, soroban, school, russian, roman, merchant)",
	Define:  mabcDefine,
}

type mabcResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Columns   int        `json:"columns"`
	Value     int        `json:"value"`
	Stand     bool       `json:"stand"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mabcOptions struct {
	preset  string
	finish  string
	scale   float64
	columns int
	value   int
	stand   bool
	seed    int64
}

type mabcReport struct {
	preset    string
	finish    string
	scale     float64
	columns   int
	value     int
	stand     bool
	seed      int64
	vertices  int
	triangles int
	submeshes int
	boundsMin [3]float64
	boundsMax [3]float64
}

func mabcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		columns int
		value   int
		stand   bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mabcDefaultPreset, "abacus `style`: suanpan, soroban, school, russian, roman, or merchant")
	fs.Float64Var(&scale, "scale", mabcDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&columns, "columns", mabcDefaultColumns, "number of bead rods or slots `count` (7..15)")
	fs.IntVar(&value, "value", mabcDefaultValue, "deterministic non-negative `number` displayed by bead positions")
	fs.BoolVar(&stand, "stand", false, "mount the abacus on an angled desk display easel or plinth")
	fs.StringVar(&finish, "finish", "", "material `finish`: rosewood, bamboo, rainbow, bronze, or ebony (empty uses style default)")
	fs.Int64Var(&seed, "seed", mabcDefaultSeed, "deterministic PRNG `seed` for subtle bead and prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh abacus takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh abacus needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "suanpan", "soroban", "school", "russian", "roman", "merchant":
		default:
			return clikit.Usagef("-style must be suanpan, soroban, school, russian, roman, or merchant, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if columns < mabcMinColumns || columns > mabcMaxColumns {
			return clikit.Usagef("-columns must be in [%d, %d], got %d", mabcMinColumns, mabcMaxColumns, columns)
		}
		if value < 0 {
			return clikit.Usagef("-value must be >= 0, got %d", value)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish == "" {
			finish = mabcDefaultFinishForPreset(preset)
		}
		switch finish {
		case "rosewood", "bamboo", "rainbow", "bronze", "ebony":
		default:
			return clikit.Usagef("-finish must be rosewood, bamboo, rainbow, bronze, or ebony, got %q", finish)
		}

		opts := mabcOptions{
			preset:  preset,
			finish:  finish,
			scale:   scale,
			columns: columns,
			value:   value,
			stand:   stand,
			seed:    seed,
		}

		built, rep, err := mabcBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh abacus: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh abacus: mkdir: %w", err)
		}
		if err := mabcWriteFileAtomic(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh abacus: write %s: %w", outPath, err)
		}

		doc := mabcResult{
			Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshabacus"},
			Output:    outPath,
			Preset:    rep.preset,
			Finish:    rep.finish,
			Scale:     rep.scale,
			Columns:   rep.columns,
			Value:     rep.value,
			Stand:     rep.stand,
			Seed:      rep.seed,
			Vertices:  rep.vertices,
			Triangles: rep.triangles,
			Submeshes: rep.submeshes,
			BoundsMin: rep.boundsMin,
			BoundsMax: rep.boundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, columns=%d, value=%d, stand=%v, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Preset, doc.Finish, doc.Columns, doc.Value, doc.Stand, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mabcDefaultFinishForPreset(preset string) string {
	switch preset {
	case "soroban":
		return "ebony"
	case "school":
		return "rainbow"
	case "russian":
		return "bamboo"
	case "roman":
		return "bronze"
	default:
		return "rosewood"
	}
}

type mabcMatSpec struct {
	name      string
	color     [3]float64 // linear RGB
	roughness float32
	metallic  float32
}

type mabcPalette struct {
	frame   mabcMatSpec
	brass   mabcMatSpec
	rod     mabcMatSpec
	beadPri mabcMatSpec
	beadAcc mabcMatSpec
	beadAlt mabcMatSpec
	leather mabcMatSpec
	paper   mabcMatSpec
}

func mabcPaletteForFinish(finish, preset string) mabcPalette {
	p := mabcPalette{
		frame: mabcMatSpec{
			name:      "abacus_frame",
			color:     mabcHexLinear(0x52, 0x20, 0x19),
			roughness: 0.42,
			metallic:  0.02,
		},
		brass: mabcMatSpec{
			name:      "abacus_brass",
			color:     mabcHexLinear(0xc9, 0x9b, 0x3b),
			roughness: 0.28,
			metallic:  0.88,
		},
		rod: mabcMatSpec{
			name:      "abacus_rod",
			color:     mabcHexLinear(0xc8, 0xa8, 0x70),
			roughness: 0.50,
			metallic:  0.04,
		},
		beadPri: mabcMatSpec{
			name:      "abacus_bead_primary",
			color:     mabcHexLinear(0x7c, 0x37, 0x20),
			roughness: 0.30,
			metallic:  0.02,
		},
		beadAcc: mabcMatSpec{
			name:      "abacus_bead_accent",
			color:     mabcHexLinear(0x3a, 0x1e, 0x16),
			roughness: 0.32,
			metallic:  0.03,
		},
		beadAlt: mabcMatSpec{
			name:      "abacus_bead_alt",
			color:     mabcHexLinear(0x2d, 0x6b, 0x4f),
			roughness: 0.26,
			metallic:  0.02,
		},
		leather: mabcMatSpec{
			name:      "abacus_prop_leather",
			color:     mabcHexLinear(0x3e, 0x22, 0x16),
			roughness: 0.68,
			metallic:  0.02,
		},
		paper: mabcMatSpec{
			name:      "abacus_prop_paper",
			color:     mabcHexLinear(0xec, 0xe2, 0xc9),
			roughness: 0.82,
			metallic:  0.00,
		},
	}

	switch finish {
	case "bamboo":
		p.frame.color = mabcHexLinear(0xc5, 0x9c, 0x5c)
		p.frame.roughness = 0.46
		p.rod.color = mabcHexLinear(0x7a, 0x7e, 0x82)
		p.rod.roughness = 0.36
		p.rod.metallic = 0.78
		p.beadPri.color = mabcHexLinear(0xd8, 0xb2, 0x72)
		p.beadAcc.color = mabcHexLinear(0x38, 0x26, 0x1a)
		p.beadAlt.color = mabcHexLinear(0xa8, 0x62, 0x32)
	case "rainbow":
		p.frame.color = mabcHexLinear(0xd4, 0xb4, 0x84)
		p.frame.roughness = 0.56
		p.rod.color = mabcHexLinear(0x9a, 0xa0, 0xa8)
		p.rod.roughness = 0.30
		p.rod.metallic = 0.82
		p.beadPri.color = mabcHexLinear(0xd6, 0x3b, 0x33)
		p.beadPri.roughness = 0.34
		p.beadAcc.color = mabcHexLinear(0x28, 0x6e, 0xc4)
		p.beadAcc.roughness = 0.34
		p.beadAlt.color = mabcHexLinear(0xe8, 0xb2, 0x24)
		p.beadAlt.roughness = 0.34
	case "bronze":
		p.frame.color = mabcHexLinear(0x6b, 0x56, 0x3a)
		p.frame.roughness = 0.44
		p.frame.metallic = 0.84
		p.brass.color = mabcHexLinear(0xd4, 0xa8, 0x48)
		p.brass.roughness = 0.26
		p.brass.metallic = 0.90
		p.rod.color = mabcHexLinear(0x4a, 0x3b, 0x28)
		p.rod.roughness = 0.48
		p.rod.metallic = 0.82
		p.beadPri.color = mabcHexLinear(0xc4, 0x94, 0x3e)
		p.beadPri.roughness = 0.30
		p.beadPri.metallic = 0.86
		p.beadAcc.color = mabcHexLinear(0x3c, 0x5c, 0x4c)
		p.beadAcc.roughness = 0.52
		p.beadAcc.metallic = 0.60
	case "ebony":
		p.frame.color = mabcHexLinear(0x1f, 0x1b, 0x1a)
		p.frame.roughness = 0.32
		p.rod.color = mabcHexLinear(0xb6, 0x9a, 0x68)
		p.rod.roughness = 0.44
		p.beadPri.color = mabcHexLinear(0x6e, 0x42, 0x22)
		p.beadPri.roughness = 0.28
		p.beadAcc.color = mabcHexLinear(0x2a, 0x24, 0x22)
		p.beadAcc.roughness = 0.28
	}

	if preset == "russian" && finish != "rainbow" {
		// Russian schoty uses curved steel wires and darker 5th/6th central counting beads.
		p.rod.color = mabcHexLinear(0x68, 0x6c, 0x72)
		p.rod.roughness = 0.34
		p.rod.metallic = 0.84
	}
	return p
}

type mabcMeshes struct {
	frame   *mabcSubmesh
	brass   *mabcSubmesh
	rod     *mabcSubmesh
	beadPri *mabcSubmesh
	beadAcc *mabcSubmesh
	beadAlt *mabcSubmesh
	leather *mabcSubmesh
	paper   *mabcSubmesh
}

func mabcNewMeshes() *mabcMeshes {
	return &mabcMeshes{
		frame:   &mabcSubmesh{},
		brass:   &mabcSubmesh{},
		rod:     &mabcSubmesh{},
		beadPri: &mabcSubmesh{},
		beadAcc: &mabcSubmesh{},
		beadAlt: &mabcSubmesh{},
		leather: &mabcSubmesh{},
		paper:   &mabcSubmesh{},
	}
}

func (g *mabcMeshes) all() []*mabcSubmesh {
	return []*mabcSubmesh{
		g.frame, g.brass, g.rod, g.beadPri, g.beadAcc, g.beadAlt, g.leather, g.paper,
	}
}

func (g *mabcMeshes) mergeFrom(other *mabcMeshes) {
	dst := g.all()
	src := other.all()
	for i := range dst {
		dst[i].appendSubmesh(src[i])
	}
}

func (g *mabcMeshes) transform(fn func(p, n mabcVec3) (mabcVec3, mabcVec3)) {
	for _, s := range g.all() {
		s.transform(fn)
	}
}

func (g *mabcMeshes) bounds() (bMin, bMax [3]float64, ok bool) {
	bMin = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, s := range g.all() {
		for _, v := range s.positions {
			ok = true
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
	if !ok {
		return [3]float64{}, [3]float64{}, false
	}
	return bMin, bMax, true
}

func mabcBuild(opts mabcOptions) (*scenemodel.Built, mabcReport, error) {
	rng := mabcNewRNG(opts.seed)
	meshes := mabcNewMeshes()

	switch opts.preset {
	case "suanpan":
		mabcBuildSuanpan(meshes, opts, rng, opts.stand)
	case "soroban":
		mabcBuildSoroban(meshes, opts, rng, opts.stand)
	case "school":
		mabcBuildSchool(meshes, opts, rng)
	case "russian":
		mabcBuildRussian(meshes, opts, rng, opts.stand)
	case "roman":
		mabcBuildRoman(meshes, opts, rng, opts.stand)
	case "merchant":
		mabcBuildMerchant(meshes, opts, rng)
	default:
		return nil, mabcReport{}, fmt.Errorf("gen mesh abacus: unsupported style %q", opts.preset)
	}

	// Ground cleanly on y=0 and apply uniform scale.
	bMin, bMax, ok := meshes.bounds()
	if !ok {
		return nil, mabcReport{}, fmt.Errorf("gen mesh abacus: generated empty mesh for style %q", opts.preset)
	}
	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	minY := bMin[1]
	sc := opts.scale
	meshes.transform(func(p, n mabcVec3) (mabcVec3, mabcVec3) {
		return mabcVec3{
			x: (p.x - cx) * sc,
			y: (p.y - minY) * sc,
			z: (p.z - cz) * sc,
		}, n
	})

	pal := mabcPaletteForFinish(opts.finish, opts.preset)
	matDefs := []struct {
		sub  *mabcSubmesh
		spec mabcMatSpec
	}{
		{meshes.frame, pal.frame},
		{meshes.brass, pal.brass},
		{meshes.rod, pal.rod},
		{meshes.beadPri, pal.beadPri},
		{meshes.beadAcc, pal.beadAcc},
		{meshes.beadAlt, pal.beadAlt},
		{meshes.leather, pal.leather},
		{meshes.paper, pal.paper},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 || len(def.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.WithArea(def.sub.positions, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name: def.spec.name,
				BaseColor: math3d.Vec4{
					X: float32(def.spec.color[0]),
					Y: float32(def.spec.color[1]),
					Z: float32(def.spec.color[2]),
					W: 1.0,
				},
				Roughness: def.spec.roughness,
				Metallic:  def.spec.metallic,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("abacus")
	if err := root.AddChild(node); err != nil {
		return nil, mabcReport{}, fmt.Errorf("gen mesh abacus: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"abacus": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "abacus",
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
	finalMin, finalMax, _ := meshes.bounds()

	rep := mabcReport{
		preset:    opts.preset,
		finish:    opts.finish,
		scale:     opts.scale,
		columns:   opts.columns,
		value:     opts.value,
		stand:     opts.stand,
		seed:      opts.seed,
		vertices:  totalVerts,
		triangles: totalTris,
		submeshes: len(parts),
		boundsMin: mabcCleanVec3(finalMin),
		boundsMax: mabcCleanVec3(finalMax),
	}
	return built, rep, nil
}

// mabcDigitAt returns the base-10 digit for column idx (0 = leftmost, cols-1 = units).
func mabcDigitAt(value, idx, cols int) int {
	posFromRight := cols - 1 - idx
	v := value
	for i := 0; i < posFromRight; i++ {
		v /= 10
		if v == 0 {
			return 0
		}
	}
	return v % 10
}

// mabcBuildSuanpan builds a traditional Chinese 2-upper / 5-lower suanpan with brass corner brackets.
func mabcBuildSuanpan(dst *mabcMeshes, opts mabcOptions, rng *mabcRNG, withStand bool) {
	ab := mabcNewMeshes()
	cols := opts.columns
	colPitch := 0.025
	innerW := float64(cols)*colPitch + 0.010
	railT := 0.015
	frameH := 0.026
	outerW := innerW + 2*railT

	upperLen := 0.056
	beamT := 0.013
	lowerLen := 0.114
	innerD := upperLen + beamT + lowerLen
	outerD := innerD + 2*railT

	// Z coordinates: -outerD/2 (top/back) to +outerD/2 (bottom/front).
	zTopOuter := -outerD / 2
	zTopInner := zTopOuter + railT
	zBeamTop := zTopInner + upperLen
	zBeamBot := zBeamTop + beamT
	zBotInner := zBeamBot + lowerLen
	zBotOuter := outerD / 2

	// Outer hardwood frame rails (top, bottom, left, right) + recessed bottom molding lip.
	mabcAddBox(ab.frame, -outerW/2, 0, zTopOuter, outerW/2, frameH, zTopInner)
	mabcAddBox(ab.frame, -outerW/2, 0, zBotInner, outerW/2, frameH, zBotOuter)
	mabcAddBox(ab.frame, -outerW/2, 0, zTopInner, -innerW/2, frameH, zBotInner)
	mabcAddBox(ab.frame, innerW/2, 0, zTopInner, outerW/2, frameH, zBotInner)
	// Horizontal divider beam (slightly recessed from top face).
	mabcAddBox(ab.frame, -innerW/2, 0.002, zBeamTop, innerW/2, frameH-0.002, zBeamBot)

	// Brass L-shaped corner reinforcement brackets with dome rivets at all four corners.
	bLen := 0.030
	bThick := 0.0022
	bH := frameH + 0.0012
	corners := [4][2]float64{
		{-1, -1},
		{1, -1},
		{-1, 1},
		{1, 1},
	}
	for _, c := range corners {
		sx, sz := c[0], c[1]
		xOuter := sx * (outerW/2 + bThick)
		xArm := sx * (outerW/2 - bLen)
		zOuter := sz * (outerD/2 + bThick)
		zArm := sz * (outerD/2 - bLen)

		// Top and bottom brass corner caps + outer corner wraps.
		x0, x1 := math.Min(xOuter, xArm), math.Max(xOuter, xArm)
		z0, z1 := math.Min(zOuter, sz*(outerD/2-railT-0.001)), math.Max(zOuter, sz*(outerD/2-railT-0.001))
		mabcAddBox(ab.brass, x0, frameH-0.0005, z0, x1, bH, z1)
		mabcAddBox(ab.brass, x0, -0.0005, z0, x1, 0.002, z1)

		x0b, x1b := math.Min(xOuter, sx*(outerW/2-railT-0.001)), math.Max(xOuter, sx*(outerW/2-railT-0.001))
		z0b, z1b := math.Min(zOuter, zArm), math.Max(zOuter, zArm)
		mabcAddBox(ab.brass, x0b, frameH-0.0005, z0b, x1b, bH, z1b)
		mabcAddBox(ab.brass, x0b, -0.0005, z0b, x1b, 0.002, z1b)

		// Outer side wrap plates.
		mabcAddBox(ab.brass,
			math.Min(xOuter, sx*outerW/2), 0, z0b,
			math.Max(xOuter, sx*outerW/2), bH, z1b)
		mabcAddBox(ab.brass,
			x0, 0, math.Min(zOuter, sz*outerD/2),
			x1, bH, math.Max(zOuter, sz*outerD/2))

		// Corner brass rivets on top face.
		rx := sx * (outerW/2 - railT*0.5)
		rz := sz * (outerD/2 - railT*0.5)
		mabcAddCylinder(ab.brass, mabcVec3{rx, bH, rz}, mabcVec3{rx, bH + 0.0018, rz}, 0.0022, 0.0016, 8, false, true)
	}

	// Bamboo bead rods and rounded oblate beads (2 upper, 5 lower).
	rodY := frameH * 0.52
	beadR := 0.0108
	beadH := 0.0138
	beadProfile := mabcSuanpanBeadProfile(beadR, beadH)
	startX := -0.5 * float64(cols-1) * colPitch

	for c := 0; c < cols; c++ {
		cx := startX + float64(c)*colPitch
		// Bamboo rod spanning full inner depth.
		mabcAddCylinder(ab.rod, mabcVec3{cx, rodY, zTopInner - 0.002}, mabcVec3{cx, rodY, zBotInner + 0.002}, 0.0021, 0.0021, 8, false, false)

		// Raised brass unit marker every 3rd column from the right.
		if (cols-1-c)%3 == 0 {
			mabcAddCylinder(ab.brass,
				mabcVec3{cx, frameH - 0.002, 0.5 * (zBeamTop + zBeamBot)},
				mabcVec3{cx, frameH + 0.0006, 0.5 * (zBeamTop + zBeamBot)},
				0.0020, 0.0018, 8, false, true)
		}

		digit := mabcDigitAt(opts.value, c, cols)
		upperActive := digit / 5 // 0 or 1
		lowerActive := digit % 5 // 0..4

		// 2 upper heaven beads (i=0 closer to top rail, i=1 closer to beam).
		for i := 0; i < 2; i++ {
			jitter := (rng.float64() - 0.5) * 0.0006
			var cz float64
			if i >= 2-upperActive {
				// Active: pushed against divider beam.
				offset := float64(1-i)*beadH + 0.5*beadH + 0.0012
				cz = zBeamTop - offset + jitter
			} else {
				// Inactive: resting near top rail.
				offset := float64(i)*beadH + 0.5*beadH + 0.0014
				cz = zTopInner + offset + jitter
			}
			mabcAddLatheZ(ab.beadPri, cx, rodY, cz, beadProfile, 14)
		}

		// 5 lower earth beads (i=0 closest to beam, i=4 closest to bottom rail).
		for i := 0; i < 5; i++ {
			jitter := (rng.float64() - 0.5) * 0.0006
			var cz float64
			if i < lowerActive {
				// Active: pushed against divider beam.
				offset := float64(i)*beadH + 0.5*beadH + 0.0012
				cz = zBeamBot + offset + jitter
			} else {
				// Inactive: resting near bottom rail.
				fromBot := 4 - i
				offset := float64(fromBot)*beadH + 0.5*beadH + 0.0014
				cz = zBotInner - offset + jitter
			}
			mabcAddLatheZ(ab.beadPri, cx, rodY, cz, beadProfile, 14)
		}
	}

	if withStand {
		mabcMountOnEasel(ab, outerW, outerD, frameH, 58.0*math.Pi/180.0)
	}
	dst.mergeFrom(ab)
}

// mabcBuildSoroban builds a sleek Japanese 1-upper / 4-lower biconical diamond-bead soroban.
func mabcBuildSoroban(dst *mabcMeshes, opts mabcOptions, rng *mabcRNG, withStand bool) {
	ab := mabcNewMeshes()
	cols := opts.columns
	colPitch := 0.0195
	innerW := float64(cols)*colPitch + 0.008
	railT := 0.0105
	frameH := 0.0185
	outerW := innerW + 2*railT

	upperLen := 0.026
	beamT := 0.009
	lowerLen := 0.068
	innerD := upperLen + beamT + lowerLen
	outerD := innerD + 2*railT

	zTopOuter := -outerD / 2
	zTopInner := zTopOuter + railT
	zBeamTop := zTopInner + upperLen
	zBeamBot := zBeamTop + beamT
	zBotInner := zBeamBot + lowerLen
	zBotOuter := outerD / 2

	// Sleek tapered outer frame rails with crisp bevel shoulder.
	mabcAddBox(ab.frame, -outerW/2, 0, zTopOuter, outerW/2, frameH, zTopInner)
	mabcAddBox(ab.frame, -outerW/2, 0, zBotInner, outerW/2, frameH, zBotOuter)
	mabcAddBox(ab.frame, -outerW/2, 0, zTopInner, -innerW/2, frameH, zBotInner)
	mabcAddBox(ab.frame, innerW/2, 0, zTopInner, outerW/2, frameH, zBotInner)
	// Subtle top trim ridges along front and back rails.
	mabcAddBox(ab.frame, -outerW/2+0.002, frameH, zTopOuter+0.002, outerW/2-0.002, frameH+0.0018, zTopInner-0.001)
	mabcAddBox(ab.frame, -outerW/2+0.002, frameH, zBotInner+0.001, outerW/2-0.002, frameH+0.0018, zBotOuter-0.002)

	// Divider beam (horizontal bar).
	mabcAddBox(ab.frame, -innerW/2, 0.002, zBeamTop, innerW/2, frameH-0.0005, zBeamBot)

	// Subtle brass corner joinery pins.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (outerW/2 - railT*0.48)
			pz := sz * (outerD/2 - railT*0.48)
			mabcAddCylinder(ab.brass, mabcVec3{px, frameH - 0.0005, pz}, mabcVec3{px, frameH + 0.0012, pz}, 0.0016, 0.0016, 8, false, true)
		}
	}

	rodY := frameH * 0.50
	beadR := 0.0086
	beadH := 0.0112
	beadProfile := mabcSorobanBeadProfile(beadR, beadH)
	startX := -0.5 * float64(cols-1) * colPitch

	for c := 0; c < cols; c++ {
		cx := startX + float64(c)*colPitch
		mabcAddCylinder(ab.rod, mabcVec3{cx, rodY, zTopInner - 0.001}, mabcVec3{cx, rodY, zBotInner + 0.001}, 0.0015, 0.0015, 8, false, false)

		// White ivory unit reset dot inlaid every 3rd column on the divider beam.
		if (cols-1-c)%3 == 0 {
			mabcAddCylinder(ab.paper,
				mabcVec3{cx, frameH - 0.001, 0.5 * (zBeamTop + zBeamBot)},
				mabcVec3{cx, frameH + 0.0005, 0.5 * (zBeamTop + zBeamBot)},
				0.0018, 0.0018, 10, false, true)
		}

		digit := mabcDigitAt(opts.value, c, cols)
		upperActive := digit / 5 // 0 or 1
		lowerActive := digit % 5 // 0..4

		// 1 upper heaven bead.
		jitter := (rng.float64() - 0.5) * 0.0004
		var uz float64
		if upperActive > 0 {
			uz = zBeamTop - 0.5*beadH - 0.0010 + jitter
		} else {
			uz = zTopInner + 0.5*beadH + 0.0010 + jitter
		}
		mabcAddLatheZ(ab.beadPri, cx, rodY, uz, beadProfile, 14)

		// 4 lower earth beads.
		for i := 0; i < 4; i++ {
			j := (rng.float64() - 0.5) * 0.0004
			var lz float64
			if i < lowerActive {
				lz = zBeamBot + float64(i)*beadH + 0.5*beadH + 0.0010 + j
			} else {
				fromBot := 3 - i
				lz = zBotInner - float64(fromBot)*beadH - 0.5*beadH - 0.0010 + j
			}
			mabcAddLatheZ(ab.beadPri, cx, rodY, lz, beadProfile, 14)
		}
	}

	if withStand {
		mabcMountOnEasel(ab, outerW, outerD, frameH, 60.0*math.Pi/180.0)
	}
	dst.mergeFrom(ab)
}

// mabcBuildSchool builds a standing A-frame wooden classroom rainbow bead abacus.
func mabcBuildSchool(dst *mabcMeshes, opts mabcOptions, rng *mabcRNG) {
	rows := opts.columns
	rowPitch := 0.024
	frameW := 0.30
	legW := 0.018
	legD := 0.020
	innerW := frameW - 2*legW

	baseClear := 0.045
	topMargin := 0.028
	totalH := baseClear + float64(rows)*rowPitch + topMargin
	footHalfZ := 0.095
	apexHalfZ := 0.016

	// Left and right A-frame front/back legs meeting at the apex.
	for _, sx := range []float64{-1, 1} {
		lx := sx * (frameW/2 - legW/2)
		// Front inclined leg (z = +footHalfZ at bottom to +apexHalfZ at top).
		mabcAddStrut(dst.frame, mabcVec3{lx, 0, footHalfZ}, mabcVec3{lx, totalH, apexHalfZ}, legW, legD)
		// Rear inclined leg (z = -footHalfZ at bottom to -apexHalfZ at top).
		mabcAddStrut(dst.frame, mabcVec3{lx, 0, -footHalfZ}, mabcVec3{lx, totalH, -apexHalfZ}, legW, legD)
		// Side horizontal A-frame tie bar near bottom.
		tieY := baseClear * 0.55
		tieZ := mabcLerp(footHalfZ, apexHalfZ, tieY/totalH)
		mabcAddBox(dst.frame, lx-legW*0.42, tieY-0.007, -tieZ, lx+legW*0.42, tieY+0.007, tieZ)
		// Brass hinge pivot cap at the apex.
		mabcAddCylinder(dst.brass,
			mabcVec3{lx - legW*0.55, totalH - 0.010, 0},
			mabcVec3{lx + legW*0.55, totalH - 0.010, 0},
			0.0055, 0.0055, 10, true, true)
	}

	// Top rounded apex bar and lower stretcher rail.
	mabcAddBox(dst.frame, -frameW/2, totalH-0.018, -apexHalfZ-0.009, frameW/2, totalH+0.006, apexHalfZ+0.009)
	mabcAddBox(dst.frame, -innerW/2, 0.016, footHalfZ-0.014, innerW/2, 0.032, footHalfZ+0.006)
	mabcAddBox(dst.frame, -innerW/2, 0.016, -footHalfZ-0.006, innerW/2, 0.032, -footHalfZ+0.014)

	// Optional presentation plinth when -stand is requested.
	if opts.stand {
		plinthW := frameW + 0.044
		plinthD := 2*footHalfZ + 0.044
		mabcAddBox(dst.frame, -plinthW/2, -0.016, -plinthD/2, plinthW/2, 0.0, plinthD/2)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mabcAddBox(dst.brass,
					sx*(plinthW/2-0.014)-0.006, -0.017, sz*(plinthD/2-0.014)-0.006,
					sx*(plinthW/2-0.014)+0.006, 0.001, sz*(plinthD/2-0.014)+0.006)
			}
		}
	}

	// Horizontal wires and 10 colorful rounded beads per row.
	beadR := 0.0098
	beadLen := 0.0165
	beadProfile := mabcSchoolBeadProfile(beadR, beadLen)
	beadTargets := []*mabcSubmesh{dst.beadPri, dst.beadAcc, dst.beadAlt}

	for r := 0; r < rows; r++ {
		ry := baseClear + (float64(r)+0.5)*rowPitch
		// Place wire along the front face of the A-frame.
		rz := mabcLerp(footHalfZ, apexHalfZ, ry/totalH)
		mabcAddCylinder(dst.rod, mabcVec3{-innerW / 2, ry, rz}, mabcVec3{innerW / 2, ry, rz}, 0.0020, 0.0020, 8, false, false)

		// Digit from bottom row (r=0 is units) upward.
		digit := mabcDigitAt(opts.value, rows-1-r, rows)
		target := beadTargets[r%len(beadTargets)]

		for b := 0; b < 10; b++ {
			jitter := (rng.float64() - 0.5) * 0.0007
			var bx float64
			if b < digit {
				// Slid to the left side.
				bx = -innerW/2 + 0.008 + (float64(b)+0.5)*beadLen + jitter
			} else {
				// Resting on the right side.
				fromRight := 9 - b
				bx = innerW/2 - 0.008 - (float64(fromRight)+0.5)*beadLen + jitter
			}
			mabcAddLatheX(target, bx, ry, rz, beadProfile, 12)
		}
	}
}

// mabcBuildRussian builds a curved-wire Russian schoty with 10 beads per wire and dark central counting beads.
func mabcBuildRussian(dst *mabcMeshes, opts mabcOptions, rng *mabcRNG, withStand bool) {
	ab := mabcNewMeshes()
	rows := opts.columns
	rowPitch := 0.023
	innerW := 0.225
	railT := 0.018
	frameH := 0.036
	outerW := innerW + 2*railT
	innerD := float64(rows)*rowPitch + 0.016
	outerD := innerD + 2*railT

	// Rectangular wooden box frame.
	mabcAddBox(ab.frame, -outerW/2, 0, -outerD/2, outerW/2, frameH, -innerD/2)
	mabcAddBox(ab.frame, -outerW/2, 0, innerD/2, outerW/2, frameH, outerD/2)
	mabcAddBox(ab.frame, -outerW/2, 0, -innerD/2, -innerW/2, frameH, innerD/2)
	mabcAddBox(ab.frame, innerW/2, 0, -innerD/2, outerW/2, frameH, innerD/2)

	// Corner brass reinforcement straps.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (outerW/2 - 0.009)
			cz := sz * (outerD/2 - 0.009)
			mabcAddBox(ab.brass, cx-0.011, frameH-0.001, cz-0.011, cx+0.011, frameH+0.0015, cz+0.011)
		}
	}

	wireBaseY := frameH * 0.56
	archHeight := 0.0125
	beadR := 0.0098
	beadLen := 0.0138
	beadProfile := mabcSuanpanBeadProfile(beadR, beadLen)

	// Quarter-kopek 4-bead separator wire index (4th from bottom when rows >= 5).
	quarterRow := -1
	if rows >= 5 {
		quarterRow = rows - 4
	}

	for r := 0; r < rows; r++ {
		rz := -innerD/2 + 0.008 + (float64(r)+0.5)*rowPitch

		// Gently arched wire spanning from -innerW/2 to +innerW/2.
		const wireSteps = 16
		pts := make([]mabcVec3, wireSteps+1)
		for s := 0; s <= wireSteps; s++ {
			t := float64(s) / float64(wireSteps)
			x := mabcLerp(-innerW/2, innerW/2, t)
			u := 2*t - 1 // -1..1
			y := wireBaseY + archHeight*(1-u*u)
			pts[s] = mabcVec3{x, y, rz}
		}
		mabcAddCurvedTube(ab.rod, pts, 0.0019, 8)

		// Brass wire anchor ferrules at both inner walls.
		mabcAddCylinder(ab.brass, mabcVec3{-innerW/2 - 0.001, wireBaseY, rz}, mabcVec3{-innerW/2 + 0.004, wireBaseY, rz}, 0.0036, 0.0032, 8, false, true)
		mabcAddCylinder(ab.brass, mabcVec3{innerW/2 - 0.004, wireBaseY, rz}, mabcVec3{innerW/2 + 0.001, wireBaseY, rz}, 0.0032, 0.0036, 8, true, false)

		beadCount := 10
		if r == quarterRow {
			beadCount = 4
		}
		digit := mabcDigitAt(opts.value, r, rows)
		if digit > beadCount {
			digit = digit % (beadCount + 1)
		}

		for b := 0; b < beadCount; b++ {
			jitter := (rng.float64() - 0.5) * 0.0005
			var bx float64
			if b < digit {
				bx = -innerW/2 + 0.007 + (float64(b)+0.5)*beadLen + jitter
			} else {
				fromRight := (beadCount - 1) - b
				bx = innerW/2 - 0.007 - (float64(fromRight)+0.5)*beadLen + jitter
			}
			t := (bx + innerW/2) / innerW
			u := 2*t - 1
			by := wireBaseY + archHeight*(1-u*u)

			// 5th and 6th central beads (indices 4 and 5) on 10-bead wires use dark accent material.
			target := ab.beadPri
			if beadCount == 10 && (b == 4 || b == 5) {
				target = ab.beadAcc
			} else if beadCount == 4 && (b == 1 || b == 2) {
				target = ab.beadAcc
			}
			mabcAddLatheX(target, bx, by, rz, beadProfile, 12)
		}
	}

	if withStand {
		mabcMountOnEasel(ab, outerW, outerD, frameH, 56.0*math.Pi/180.0)
	}
	dst.mergeFrom(ab)
}

// mabcBuildRoman builds a compact cast-bronze slotted Roman pocket hand-abacus with sliding brass studs.
func mabcBuildRoman(dst *mabcMeshes, opts mabcOptions, rng *mabcRNG, withStand bool) {
	ab := mabcNewMeshes()
	cols := opts.columns
	colPitch := 0.0135
	plateW := float64(cols)*colPitch + 0.028
	plateD := 0.098
	plateT := 0.0055
	rimH := 0.0085
	rimW := 0.007

	// Main cast-bronze tablet base plate.
	mabcAddBox(ab.frame, -plateW/2, 0, -plateD/2, plateW/2, plateT, plateD/2)

	// Raised beaded outer bronze rim border.
	mabcAddBox(ab.frame, -plateW/2, plateT, -plateD/2, plateW/2, rimH, -plateD/2+rimW)
	mabcAddBox(ab.frame, -plateW/2, plateT, plateD/2-rimW, plateW/2, rimH, plateD/2)
	mabcAddBox(ab.frame, -plateW/2, plateT, -plateD/2+rimW, -plateW/2+rimW, rimH, plateD/2-rimW)
	mabcAddBox(ab.frame, plateW/2-rimW, plateT, -plateD/2+rimW, plateW/2, rimH, plateD/2-rimW)

	// Central horizontal numeral band separating upper (5-unit) and lower (1-unit) slots.
	zBandTop := -0.016
	zBandBot := -0.004
	mabcAddBox(ab.frame, -plateW/2+rimW, plateT, zBandTop, plateW/2-rimW, plateT+0.0022, zBandBot)

	// Decorative corner bronze bosses.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (plateW/2 - rimW*0.5)
			bz := sz * (plateD/2 - rimW*0.5)
			mabcAddCylinder(ab.brass, mabcVec3{bx, rimH, bz}, mabcVec3{bx, rimH + 0.0020, bz}, 0.0024, 0.0018, 8, false, true)
		}
	}

	// Small top carrying loop.
	mabcAddBox(ab.brass, -0.012, 0.001, -plateD/2-0.009, 0.012, plateT-0.001, -plateD/2-0.005)
	mabcAddBox(ab.brass, -0.012, 0.001, -plateD/2-0.005, -0.008, plateT-0.001, -plateD/2)
	mabcAddBox(ab.brass, 0.008, 0.001, -plateD/2-0.005, 0.012, plateT-0.001, -plateD/2)

	// Vertical recessed guide channels (dark bronze rails) and sliding brass studs.
	zUpperStart := -plateD/2 + rimW + 0.005
	zUpperEnd := zBandTop - 0.004
	zLowerStart := zBandBot + 0.004
	zLowerEnd := plateD/2 - rimW - 0.005

	studProfile := mabcRomanStudProfile(0.0042, 0.0068)
	startX := -0.5 * float64(cols-1) * colPitch

	for c := 0; c < cols; c++ {
		cx := startX + float64(c)*colPitch
		// Dark recessed slot groove representation (raised guide rails + recessed dark slot strip).
		mabcAddBox(ab.rod, cx-0.0018, plateT-0.0002, zUpperStart, cx+0.0018, plateT+0.0009, zUpperEnd)
		mabcAddBox(ab.rod, cx-0.0018, plateT-0.0002, zLowerStart, cx+0.0018, plateT+0.0009, zLowerEnd)

		// Engraved numeral boss on the central band.
		mabcAddBox(ab.brass, cx-0.0022, plateT+0.0022, zBandTop+0.0025, cx+0.0022, plateT+0.0034, zBandBot-0.0025)

		digit := mabcDigitAt(opts.value, c, cols)
		upperActive := digit / 5
		lowerActive := digit % 5

		// 1 upper sliding brass stud.
		j := (rng.float64() - 0.5) * 0.0003
		uz := zUpperStart + 0.0045 + j
		if upperActive > 0 {
			uz = zUpperEnd - 0.0045 + j
		}
		mabcAddLatheY(ab.brass, cx, plateT, uz, studProfile, 12)

		// 4 lower sliding brass studs.
		studStep := 0.0092
		for i := 0; i < 4; i++ {
			jj := (rng.float64() - 0.5) * 0.0003
			var lz float64
			if i < lowerActive {
				lz = zLowerStart + 0.0048 + float64(i)*studStep + jj
			} else {
				fromBot := 3 - i
				lz = zLowerEnd - 0.0048 - float64(fromBot)*studStep + jj
			}
			mabcAddLatheY(ab.brass, cx, plateT, lz, studProfile, 12)
		}
	}

	if withStand {
		mabcMountOnEasel(ab, plateW, plateD, rimH, 62.0*math.Pi/180.0)
	}
	dst.mergeFrom(ab)
}

// mabcBuildMerchant builds a suanpan abacus resting beside an open leather ledger, inkwell, and stacked brass coins.
func mabcBuildMerchant(dst *mabcMeshes, opts mabcOptions, rng *mabcRNG) {
	// 1. Build the suanpan abacus and shift it to the left side of the merchant desk arrangement.
	ab := mabcNewMeshes()
	mabcBuildSuanpan(ab, opts, rng, opts.stand)
	abMin, abMax, _ := ab.bounds()
	abW := abMax[0] - abMin[0]
	abShiftX := -(abW*0.5 + 0.032)
	abMinY := abMin[1]
	ab.transform(func(p, n mabcVec3) (mabcVec3, mabcVec3) {
		return mabcVec3{p.x + abShiftX, p.y - abMinY, p.z + 0.012}, n
	})
	dst.mergeFrom(ab)

	// 2. Open leather-bound merchant ledger on the right side.
	ledgerX := 0.135
	ledgerZ := 0.010
	pageW := 0.112
	pageD := 0.176
	coverT := 0.0045
	pageH := 0.014

	// Left and right leather covers + central leather spine.
	mabcAddBox(dst.leather, ledgerX-pageW-0.006, 0, ledgerZ-pageD/2-0.005, ledgerX-0.002, coverT, ledgerZ+pageD/2+0.005)
	mabcAddBox(dst.leather, ledgerX+0.002, 0, ledgerZ-pageD/2-0.005, ledgerX+pageW+0.006, coverT, ledgerZ+pageD/2+0.005)
	mabcAddBox(dst.leather, ledgerX-0.008, 0, ledgerZ-pageD/2-0.006, ledgerX+0.008, coverT+0.002, ledgerZ+pageD/2+0.006)

	// Stepped open cream parchment page blocks with gentle arch away from spine.
	const pageStrips = 5
	for side := -1; side <= 1; side += 2 {
		s := float64(side)
		for i := 0; i < pageStrips; i++ {
			t0 := float64(i) / float64(pageStrips)
			t1 := float64(i+1) / float64(pageStrips)
			x0 := ledgerX + s*(0.003+t0*(pageW-0.003))
			x1 := ledgerX + s*(0.003+t1*(pageW-0.003))
			xm := 0.5 * (t0 + t1)
			arch := math.Sin(xm*math.Pi) * 0.0045
			mabcAddBox(dst.paper,
				math.Min(x0, x1), coverT, ledgerZ-pageD/2,
				math.Max(x0, x1), coverT+pageH+arch, ledgerZ+pageD/2)
		}
	}

	// Brass corner guards and ribbon bookmark clasp on the ledger.
	mabcAddBox(dst.brass, ledgerX+pageW-0.008, coverT, ledgerZ-pageD/2-0.006, ledgerX+pageW+0.007, coverT+0.003, ledgerZ-pageD/2+0.010)
	mabcAddBox(dst.brass, ledgerX+pageW-0.008, coverT, ledgerZ+pageD/2-0.010, ledgerX+pageW+0.007, coverT+0.003, ledgerZ+pageD/2+0.006)
	mabcAddBox(dst.brass, ledgerX-0.003, coverT+pageH+0.001, ledgerZ-pageD/2-0.002, ledgerX+0.003, coverT+pageH+0.003, ledgerZ+pageD/2+0.012)

	// 3. Turned inkwell with brass collar and slender quill pen behind the ledger.
	inkX := ledgerX + 0.075
	inkZ := ledgerZ - pageD/2 - 0.044
	inkProfile := [][2]float64{
		{0.000, 0.019},
		{0.004, 0.021},
		{0.022, 0.020},
		{0.030, 0.013},
		{0.036, 0.010},
	}
	mabcAddLatheY(dst.leather, inkX, 0, inkZ, inkProfile, 14)
	// Brass neck collar and open hinged lid.
	mabcAddCylinder(dst.brass, mabcVec3{inkX, 0.034, inkZ}, mabcVec3{inkX, 0.042, inkZ}, 0.0115, 0.0108, 12, true, true)
	mabcAddBox(dst.brass, inkX+0.009, 0.039, inkZ-0.009, inkX+0.024, 0.042, inkZ+0.009)
	// Quill shaft + feather vane rising at a slight diagonal from the inkwell.
	quillBase := mabcVec3{inkX, 0.026, inkZ}
	quillMid := mabcVec3{inkX + 0.028, 0.115, inkZ - 0.018}
	quillTip := mabcVec3{inkX + 0.048, 0.178, inkZ - 0.032}
	mabcAddCylinder(dst.paper, quillBase, quillTip, 0.0020, 0.0008, 8, true, true)
	mabcAddStrut(dst.paper, quillMid, quillTip, 0.014, 0.0025)

	// 4. Stacked brass/gold merchant coins + two loose coins in front of the ledger.
	coinR := 0.0115
	coinT := 0.0026
	stacks := []struct {
		x, z  float64
		count int
	}{
		{ledgerX - 0.075, ledgerZ + pageD/2 + 0.036, 7},
		{ledgerX - 0.046, ledgerZ + pageD/2 + 0.044, 4},
		{ledgerX - 0.060, ledgerZ + pageD/2 + 0.062, 5},
	}
	for _, st := range stacks {
		for k := 0; k < st.count; k++ {
			ox := (rng.float64() - 0.5) * 0.0018
			oz := (rng.float64() - 0.5) * 0.0018
			y0 := float64(k) * coinT
			mabcAddCylinder(dst.brass, mabcVec3{st.x + ox, y0, st.z + oz}, mabcVec3{st.x + ox, y0 + coinT*0.92, st.z + oz}, coinR, coinR, 14, true, true)
		}
	}
	// Two loose flat coins beside the stacks.
	mabcAddCylinder(dst.brass, mabcVec3{ledgerX - 0.018, 0, ledgerZ + pageD/2 + 0.038}, mabcVec3{ledgerX - 0.018, coinT, ledgerZ + pageD/2 + 0.038}, coinR, coinR, 14, true, true)
	mabcAddCylinder(dst.brass, mabcVec3{ledgerX + 0.008, 0, ledgerZ + pageD/2 + 0.048}, mabcVec3{ledgerX + 0.008, coinT, ledgerZ + pageD/2 + 0.048}, coinR, coinR, 14, true, true)
}

// mabcMountOnEasel tilts an abacus around X and adds a twin-leg hardwood + brass desk display easel underneath.
func mabcMountOnEasel(ab *mabcMeshes, abW, abD, abH, tiltRad float64) {
	cosA := math.Cos(tiltRad)
	sinA := math.Sin(tiltRad)

	// Rotate around X so -Z (top edge) lifts into +Y, facing +Z.
	ab.transform(func(p, n mabcVec3) (mabcVec3, mabcVec3) {
		ry := p.y*cosA - p.z*sinA
		rz := p.y*sinA + p.z*cosA
		ny := n.y*cosA - n.z*sinA
		nz := n.y*sinA + n.z*cosA
		return mabcVec3{p.x, ry, rz}, mabcVec3{n.x, ny, nz}
	})

	bMin, bMax, ok := ab.bounds()
	if !ok {
		return
	}
	ledgeY := 0.014
	shiftY := ledgeY - bMin[1]
	ab.transform(func(p, n mabcVec3) (mabcVec3, mabcVec3) {
		return mabcVec3{p.x, p.y + shiftY, p.z}, n
	})
	bMin, bMax, _ = ab.bounds()

	// Build two angled wooden easel legs and a front retaining lip with brass hinge pins.
	easelHalfX := math.Max(0.035, abW*0.30)
	legT := 0.012
	frontZ := bMax[2] + 0.006
	topY := math.Max(0.06, (bMax[1]-ledgeY)*0.72+ledgeY)
	backFootZ := bMin[2] - 0.045

	for _, sx := range []float64{-1, 1} {
		lx := sx * easelHalfX
		// Front inclined cradle upright resting behind the tilted abacus.
		uprightBot := mabcVec3{lx, 0, frontZ - 0.010}
		uprightTop := mabcVec3{lx, topY, bMin[2] + 0.015}
		mabcAddStrut(ab.frame, uprightBot, uprightTop, legT, legT)

		// Rear hinged support strut angled backward to ground.
		rearFoot := mabcVec3{lx, 0, backFootZ}
		mabcAddStrut(ab.frame, rearFoot, uprightTop, legT*0.88, legT*0.88)

		// Front horizontal lip bracket catching the bottom rail of the abacus.
		mabcAddBox(ab.frame, lx-legT*0.5, 0, frontZ-0.018, lx+legT*0.5, ledgeY+0.008, frontZ+0.008)
		mabcAddBox(ab.frame, lx-legT*0.5, ledgeY, frontZ+0.002, lx+legT*0.5, ledgeY+0.014+abH*0.25, frontZ+0.009)

		// Brass easel hinge pin at apex and foot shoe.
		mabcAddCylinder(ab.brass,
			mabcVec3{lx - legT*0.65, uprightTop.y, uprightTop.z},
			mabcVec3{lx + legT*0.65, uprightTop.y, uprightTop.z},
			0.0032, 0.0032, 8, true, true)
	}

	// Crossbar connecting the two easel legs.
	barY := topY * 0.42
	barZ := mabcLerp(frontZ-0.010, bMin[2]+0.015, 0.42)
	mabcAddBox(ab.frame, -easelHalfX, barY-0.006, barZ-0.005, easelHalfX, barY+0.006, barZ+0.005)
	// Brass tie-rod between front and back easel legs.
	mabcAddCylinder(ab.brass,
		mabcVec3{-easelHalfX, topY * 0.28, mabcLerp(backFootZ, bMin[2]+0.015, 0.28)},
		mabcVec3{easelHalfX, topY * 0.28, mabcLerp(backFootZ, bMin[2]+0.015, 0.28)},
		0.0022, 0.0022, 8, true, true)
}

func mabcSuanpanBeadProfile(r, h float64) [][2]float64 {
	hh := h * 0.5
	return [][2]float64{
		{-hh, r * 0.34},
		{-hh * 0.82, r * 0.72},
		{-hh * 0.42, r * 0.96},
		{0, r},
		{hh * 0.42, r * 0.96},
		{hh * 0.82, r * 0.72},
		{hh, r * 0.34},
	}
}

func mabcSorobanBeadProfile(r, h float64) [][2]float64 {
	hh := h * 0.5
	return [][2]float64{
		{-hh, r * 0.28},
		{-hh * 0.06, r * 0.98},
		{0, r},
		{hh * 0.06, r * 0.98},
		{hh, r * 0.28},
	}
}

func mabcSchoolBeadProfile(r, h float64) [][2]float64 {
	hh := h * 0.5
	return [][2]float64{
		{-hh, r * 0.38},
		{-hh * 0.86, r * 0.78},
		{-hh * 0.45, r * 0.98},
		{0, r},
		{hh * 0.45, r * 0.98},
		{hh * 0.86, r * 0.78},
		{hh, r * 0.38},
	}
}

func mabcRomanStudProfile(r, h float64) [][2]float64 {
	return [][2]float64{
		{0.0, r * 0.55},
		{h * 0.42, r * 0.48},
		{h * 0.55, r * 1.00},
		{h * 0.82, r * 0.98},
		{h, r * 0.62},
		{h, 0.0},
	}
}

type mabcVec3 struct {
	x, y, z float64
}

type mabcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mabcSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mabcNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mabcSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mabcSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mabcSubmesh) appendSubmesh(src *mabcSubmesh) {
	if len(src.positions) == 0 {
		return
	}
	base := uint32(len(m.positions))
	m.positions = append(m.positions, src.positions...)
	m.normals = append(m.normals, src.normals...)
	m.uvs = append(m.uvs, src.uvs...)
	for _, idx := range src.indices {
		m.indices = append(m.indices, base+idx)
	}
}

func (m *mabcSubmesh) transform(fn func(p, n mabcVec3) (mabcVec3, mabcVec3)) {
	for i := range m.positions {
		p := mabcVec3{float64(m.positions[i].X), float64(m.positions[i].Y), float64(m.positions[i].Z)}
		n := mabcVec3{float64(m.normals[i].X), float64(m.normals[i].Y), float64(m.normals[i].Z)}
		np, nn := fn(p, n)
		nx, ny, nz := mabcNormalize3(nn.x, nn.y, nn.z)
		m.positions[i] = math3d.Vec3{X: float32(np.x), Y: float32(np.y), Z: float32(np.z)}
		m.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	}
}

// mabcAddBox adds an axis-aligned box [x0,x1] x [y0,y1] x [z0,z1] with outward flat normals.
func mabcAddBox(m *mabcSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 <= 1e-9 || y1-y0 <= 1e-9 || z1-z0 <= 1e-9 {
		return
	}

	faces := []struct {
		n mabcVec3
		v [4]mabcVec3
	}{
		{mabcVec3{0, 0, 1}, [4]mabcVec3{{x0, y0, z1}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z1}}},
		{mabcVec3{0, 0, -1}, [4]mabcVec3{{x1, y0, z0}, {x0, y0, z0}, {x0, y1, z0}, {x1, y1, z0}}},
		{mabcVec3{1, 0, 0}, [4]mabcVec3{{x1, y0, z1}, {x1, y0, z0}, {x1, y1, z0}, {x1, y1, z1}}},
		{mabcVec3{-1, 0, 0}, [4]mabcVec3{{x0, y0, z0}, {x0, y0, z1}, {x0, y1, z1}, {x0, y1, z0}}},
		{mabcVec3{0, 1, 0}, [4]mabcVec3{{x0, y1, z1}, {x1, y1, z1}, {x1, y1, z0}, {x0, y1, z0}}},
		{mabcVec3{0, -1, 0}, [4]mabcVec3{{x0, y0, z0}, {x1, y0, z0}, {x1, y0, z1}, {x0, y0, z1}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		a := m.addVertex(f.v[0].x, f.v[0].y, f.v[0].z, f.n.x, f.n.y, f.n.z, uvs[0][0], uvs[0][1])
		b := m.addVertex(f.v[1].x, f.v[1].y, f.v[1].z, f.n.x, f.n.y, f.n.z, uvs[1][0], uvs[1][1])
		c := m.addVertex(f.v[2].x, f.v[2].y, f.v[2].z, f.n.x, f.n.y, f.n.z, uvs[2][0], uvs[2][1])
		d := m.addVertex(f.v[3].x, f.v[3].y, f.v[3].z, f.n.x, f.n.y, f.n.z, uvs[3][0], uvs[3][1])
		m.addQuad(a, b, c, d)
	}
}

// mabcAddStrut adds an oriented rectangular beam from point a to point b with cross-section w x d.
func mabcAddStrut(m *mabcSubmesh, a, b mabcVec3, w, d float64) {
	dx, dy, dz := b.x-a.x, b.y-a.y, b.z-a.z
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-9 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	ux, uy, uz := mabcOrthoBasisX(ax, ay, az)
	vx, vy, vz := mabcCross(ax, ay, az, ux, uy, uz)

	hw, hd := 0.5*w, 0.5*d
	corner := func(base mabcVec3, su, sv float64) mabcVec3 {
		return mabcVec3{
			x: base.x + su*hw*ux + sv*hd*vx,
			y: base.y + su*hw*uy + sv*hd*vy,
			z: base.z + su*hw*uz + sv*hd*vz,
		}
	}

	p00 := corner(a, -1, -1)
	p10 := corner(a, 1, -1)
	p11 := corner(a, 1, 1)
	p01 := corner(a, -1, 1)
	q00 := corner(b, -1, -1)
	q10 := corner(b, 1, -1)
	q11 := corner(b, 1, 1)
	q01 := corner(b, -1, 1)

	addFace := func(v0, v1, v2, v3 mabcVec3, n mabcVec3) {
		i0 := m.addVertex(v0.x, v0.y, v0.z, n.x, n.y, n.z, 0, 0)
		i1 := m.addVertex(v1.x, v1.y, v1.z, n.x, n.y, n.z, 1, 0)
		i2 := m.addVertex(v2.x, v2.y, v2.z, n.x, n.y, n.z, 1, 1)
		i3 := m.addVertex(v3.x, v3.y, v3.z, n.x, n.y, n.z, 0, 1)
		m.addQuad(i0, i1, i2, i3)
	}

	// Four side faces + two end caps with outward normals.
	addFace(p10, p11, q11, q10, mabcVec3{ux, uy, uz})
	addFace(p01, p00, q00, q01, mabcVec3{-ux, -uy, -uz})
	addFace(p11, p01, q01, q11, mabcVec3{vx, vy, vz})
	addFace(p00, p10, q10, q00, mabcVec3{-vx, -vy, -vz})
	addFace(p00, p01, p11, p10, mabcVec3{-ax, -ay, -az})
	addFace(q00, q10, q11, q01, mabcVec3{ax, ay, az})
}

// mabcAddCylinder adds a cylinder or frustum between a and b.
func mabcAddCylinder(m *mabcSubmesh, a, b mabcVec3, r0, r1 float64, segs int, capA, capB bool) {
	dx, dy, dz := b.x-a.x, b.y-a.y, b.z-a.z
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-9 || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	ux, uy, uz := mabcOrthoBasisX(ax, ay, az)
	vx, vy, vz := mabcCross(ax, ay, az, ux, uy, uz)

	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	dr := r0 - r1
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ca*ux + sa*vx
		ry := ca*uy + sa*vy
		rz := ca*uz + sa*vz
		nx := rx*length + ax*dr
		ny := ry*length + ay*dr
		nz := rz*length + az*dr
		ringA[i] = m.addVertex(a.x+rx*r0, a.y+ry*r0, a.z+rz*r0, nx, ny, nz, u, 0)
		ringB[i] = m.addVertex(b.x+rx*r1, b.y+ry*r1, b.z+rz*r1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ringA[i], ringA[i+1], ringB[i+1], ringB[i])
	}

	if capA && r0 > 1e-9 {
		center := m.addVertex(a.x, a.y, a.z, -ax, -ay, -az, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := a.x + (ca*ux+sa*vx)*r0
			py := a.y + (ca*uy+sa*vy)*r0
			pz := a.z + (ca*uz+sa*vz)*r0
			capRing[i] = m.addVertex(px, py, pz, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, capRing[(i+1)%segs], capRing[i])
		}
	}
	if capB && r1 > 1e-9 {
		center := m.addVertex(b.x, b.y, b.z, ax, ay, az, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := b.x + (ca*ux+sa*vx)*r1
			py := b.y + (ca*uy+sa*vy)*r1
			pz := b.z + (ca*uz+sa*vz)*r1
			capRing[i] = m.addVertex(px, py, pz, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, capRing[i], capRing[(i+1)%segs])
		}
	}
}

// mabcAddLatheAxis revolves a 2D profile [][2]float64{axialOffset, radius} around axis (ax,ay,az) centered at origin.
func mabcAddLatheAxis(m *mabcSubmesh, origin, axis mabcVec3, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	ax, ay, az := mabcNormalize3(axis.x, axis.y, axis.z)
	ux, uy, uz := mabcOrthoBasisX(ax, ay, az)
	vx, vy, vz := mabcCross(ax, ay, az, ux, uy, uz)

	rings := make([][]uint32, len(profile))
	for p := range profile {
		t := profile[p][0]
		r := profile[p][1]
		// Estimate tangent along profile for smooth outward normal.
		var dt, dr float64
		if p == 0 {
			dt = profile[1][0] - profile[0][0]
			dr = profile[1][1] - profile[0][1]
		} else if p == len(profile)-1 {
			dt = profile[p][0] - profile[p-1][0]
			dr = profile[p][1] - profile[p-1][1]
		} else {
			dt = profile[p+1][0] - profile[p-1][0]
			dr = profile[p+1][1] - profile[p-1][1]
		}
		// Outward normal in (axial, radial) plane is (-dr, dt).
		nAxial := -dr
		nRadial := dt

		vCoord := float64(p) / float64(len(profile)-1)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ca*ux + sa*vx
			ry := ca*uy + sa*vy
			rz := ca*uz + sa*vz

			px := origin.x + t*ax + r*rx
			py := origin.y + t*ay + r*ry
			pz := origin.z + t*az + r*rz
			nx := nAxial*ax + nRadial*rx
			ny := nAxial*ay + nRadial*ry
			nz := nAxial*az + nRadial*rz
			ring[s] = m.addVertex(px, py, pz, nx, ny, nz, uCoord, vCoord)
		}
		rings[p] = ring
	}

	for p := 0; p < len(profile)-1; p++ {
		for s := 0; s < segs; s++ {
			m.addQuad(rings[p][s], rings[p][s+1], rings[p+1][s+1], rings[p+1][s])
		}
	}
}

func mabcAddLatheX(m *mabcSubmesh, cx, cy, cz float64, profile [][2]float64, segs int) {
	mabcAddLatheAxis(m, mabcVec3{cx, cy, cz}, mabcVec3{1, 0, 0}, profile, segs)
}

func mabcAddLatheY(m *mabcSubmesh, cx, cy, cz float64, profile [][2]float64, segs int) {
	mabcAddLatheAxis(m, mabcVec3{cx, cy, cz}, mabcVec3{0, 1, 0}, profile, segs)
}

func mabcAddLatheZ(m *mabcSubmesh, cx, cy, cz float64, profile [][2]float64, segs int) {
	mabcAddLatheAxis(m, mabcVec3{cx, cy, cz}, mabcVec3{0, 0, 1}, profile, segs)
}

// mabcAddCurvedTube sweeps a circular cross-section along a polyline.
func mabcAddCurvedTube(m *mabcSubmesh, pts []mabcVec3, radius float64, segs int) {
	if len(pts) < 2 || segs < 3 || radius <= 1e-9 {
		return
	}
	rings := make([][]uint32, len(pts))
	for i, pt := range pts {
		var tx, ty, tz float64
		if i == 0 {
			tx, ty, tz = pts[1].x-pts[0].x, pts[1].y-pts[0].y, pts[1].z-pts[0].z
		} else if i == len(pts)-1 {
			tx, ty, tz = pts[i].x-pts[i-1].x, pts[i].y-pts[i-1].y, pts[i].z-pts[i-1].z
		} else {
			tx, ty, tz = pts[i+1].x-pts[i-1].x, pts[i+1].y-pts[i-1].y, pts[i+1].z-pts[i-1].z
		}
		tx, ty, tz = mabcNormalize3(tx, ty, tz)
		// Keep stable reference frame using world Z when tangent is roughly in X-Y plane.
		ux, uy, uz := mabcCross(0, 0, 1, tx, ty, tz)
		if ux*ux+uy*uy+uz*uz < 1e-6 {
			ux, uy, uz = mabcOrthoBasisX(tx, ty, tz)
		} else {
			ux, uy, uz = mabcNormalize3(ux, uy, uz)
		}
		vx, vy, vz := mabcCross(tx, ty, tz, ux, uy, uz)

		vCoord := float64(i) / float64(len(pts)-1)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx := ca*ux + sa*vx
			ny := ca*uy + sa*vy
			nz := ca*uz + sa*vz
			ring[s] = m.addVertex(pt.x+nx*radius, pt.y+ny*radius, pt.z+nz*radius, nx, ny, nz, uCoord, vCoord)
		}
		rings[i] = ring
	}
	for i := 0; i < len(pts)-1; i++ {
		for s := 0; s < segs; s++ {
			m.addQuad(rings[i][s], rings[i][s+1], rings[i+1][s+1], rings[i+1][s])
		}
	}
}

func mabcOrthoBasisX(ax, ay, az float64) (float64, float64, float64) {
	rx, ry, rz := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		rx, ry, rz = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mabcCross(rx, ry, rz, ax, ay, az)
	return mabcNormalize3(ux, uy, uz)
}

func mabcCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mabcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mabcLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mabcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mabcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mabcCleanZero(v[0]), mabcCleanZero(v[1]), mabcCleanZero(v[2])}
}

func mabcHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mabcSRGBToLinear(float64(r) / 255.0),
		mabcSRGBToLinear(float64(g) / 255.0),
		mabcSRGBToLinear(float64(b) / 255.0),
	}
}

func mabcSRGBToLinear(c float64) float64 {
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

type mabcRNG struct {
	state uint64
}

func mabcNewRNG(seed int64) *mabcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mabcRNG{state: s}
}

func (r *mabcRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mabcRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mabcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshabacus-*.tmp")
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
