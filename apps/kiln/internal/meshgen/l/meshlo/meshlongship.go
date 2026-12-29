package meshlo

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

const (
	mlngsDefaultStyle   = "drakkar"
	mlngsDefaultWidth   = 4.2
	mlngsDefaultDepth   = 18.0
	mlngsDefaultHeight  = 11.5
	mlngsDefaultShields = true
	mlngsDefaultSail    = 0.8
	mlngsDefaultSeed    = int64(1)
)

var MeshlongshipCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshlongship",
	Summary: "Generate procedural Norse Viking longship GLBs: dragon-prow drakkar war ship, wide trading knarr, sleek raiding snekkja, and a small karve or other Viking boat with its oars out",
	Define:  mlngsDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"rowed-drakkar", "drakkar"}, {"rowed-knarr", "knarr"}, {"karve", "karve"}},
	Flags:   map[string]string{"shield-count": "shields"},
	Command: mvkbtCommand,
})

type mlngsOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Shields bool
	Sail    float64
	Seed    int64
}

type mlngsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Shields   bool       `json:"shields"`
	Sail      float64    `json:"sail"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mlngsResult struct {
	clikit.Result
	mlngsReport
}

func mlngsDefaultOptions() mlngsOptions {
	return mlngsOptions{
		Style:   mlngsDefaultStyle,
		Width:   mlngsDefaultWidth,
		Depth:   mlngsDefaultDepth,
		Height:  mlngsDefaultHeight,
		Shields: mlngsDefaultShields,
		Sail:    mlngsDefaultSail,
		Seed:    mlngsDefaultSeed,
	}
}

func mlngsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mlngsDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		shields bool
		sail    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.StringVar(&style, "style", defaults.Style, "Viking ship `style`: drakkar, knarr, or snekkja")
	fs.Float64Var(&width, "width", defaults.Width, "hull beam width along X in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "hull overall length along Z in `metres` (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall mast height along Y in `metres` (> 0)")
	fs.BoolVar(&shields, "shields", defaults.Shields, "mount painted round bossed shields along port and starboard gunwale rails")
	fs.Float64Var(&sail, "sail", defaults.Sail, "square wool sail deploy and billow `factor` in [0, 1]")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for plank, shield, cargo, and sail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh longship takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh longship needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mlngsValidStyle(style) {
			return clikit.Usagef("-style must be drakkar, knarr, or snekkja, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(sail) || math.IsInf(sail, 0) || sail < 0 || sail > 1 {
			return clikit.Usagef("-sail must be finite and in [0, 1], got %v", sail)
		}

		opts := mlngsOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Shields: shields,
			Sail:    sail,
			Seed:    seed,
		}

		rep, err := mlngsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlngsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshlongship"},
			mlngsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, shields=%t, sail=%.2f, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Shields, rep.Sail, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mlngsValidStyle(s string) bool {
	switch s {
	case "drakkar", "knarr", "snekkja":
		return true
	default:
		return false
	}
}

type mlngsBuilders struct {
	oakHull     *mlngsSubmesh
	oakDeck     *mlngsSubmesh
	carvedWood  *mlngsSubmesh
	iron        *mlngsSubmesh
	rope        *mlngsSubmesh
	sailPrimary *mlngsSubmesh
	sailCream   *mlngsSubmesh
	shieldRed   *mlngsSubmesh
	shieldGold  *mlngsSubmesh
}

// mlngsHullSpec holds style-tuned parametric hull dimensions.
type mlngsHullSpec struct {
	halfBeam   float64 // midship half-beam along X
	halfLen    float64 // keel/hull half-length along Z
	hullDepth  float64 // midship hull depth from keel to gunwale
	sheerRise  float64 // extra gunwale lift toward bow and stern
	rockerRise float64 // upward keel curvature near bow and stern
	beamExp    float64 // exponent controlling entry fullness (smaller = fuller cargo hull)
	bilgeExp   float64 // cross-section curvature from keel to gunwale
	postRise   float64 // soaring stem/stern post height above gunwale end
	postReach  float64 // forward/aft sweep of stem/stern post
	deckFrac   float64 // deck height as fraction of midship hullDepth
	mastHeight float64 // mast height above keel
	yardSpan   float64 // horizontal yardarm length
}

func mlngsMakeHullSpec(opts mlngsOptions) mlngsHullSpec {
	baseHullH := math.Min(opts.Height*0.18, math.Max(opts.Width*0.36, 0.8))
	s := mlngsHullSpec{
		halfBeam:   opts.Width * 0.5,
		halfLen:    opts.Depth * 0.45,
		hullDepth:  baseHullH,
		sheerRise:  baseHullH * 0.72,
		rockerRise: baseHullH * 0.36,
		beamExp:    0.58,
		bilgeExp:   0.62,
		postRise:   baseHullH * 1.45,
		postReach:  opts.Depth * 0.055,
		deckFrac:   0.52,
		mastHeight: opts.Height,
		yardSpan:   math.Min(opts.Width*2.05, opts.Depth*0.48),
	}

	switch opts.Style {
	case "knarr":
		// Deeper, broader ocean-going cargo merchant hull with shorter stout rig.
		s.halfBeam = opts.Width * 0.54
		s.halfLen = opts.Depth * 0.44
		s.hullDepth = baseHullH * 1.38
		s.sheerRise = s.hullDepth * 0.62
		s.rockerRise = s.hullDepth * 0.28
		s.beamExp = 0.42
		s.bilgeExp = 0.48
		s.postRise = s.hullDepth * 0.95
		s.postReach = opts.Depth * 0.048
		s.deckFrac = 0.40
		s.mastHeight = opts.Height * 0.92
		s.yardSpan = math.Min(opts.Width*1.85, opts.Depth*0.44)
	case "snekkja":
		// Sleek, low-profile narrow river and coastal raiding longship.
		s.halfBeam = opts.Width * 0.44
		s.halfLen = opts.Depth * 0.46
		s.hullDepth = baseHullH * 0.84
		s.sheerRise = s.hullDepth * 0.68
		s.rockerRise = s.hullDepth * 0.32
		s.beamExp = 0.72
		s.bilgeExp = 0.68
		s.postRise = s.hullDepth * 1.20
		s.postReach = opts.Depth * 0.050
		s.deckFrac = 0.56
		s.mastHeight = opts.Height * 0.96
		s.yardSpan = math.Min(opts.Width*1.90, opts.Depth*0.44)
	}
	return s
}

func (s mlngsHullSpec) halfBeamAt(u float64) float64 {
	au := math.Min(1.0, math.Abs(u))
	t := 1.0 - au*au
	if t <= 0 {
		return 0.03 * s.halfBeam
	}
	return s.halfBeam * (0.03 + 0.97*math.Pow(t, s.beamExp))
}

func (s mlngsHullSpec) keelYAt(u float64) float64 {
	au := math.Min(1.0, math.Abs(u))
	return s.rockerRise * math.Pow(au, 2.6)
}

func (s mlngsHullSpec) gunwaleYAt(u float64) float64 {
	au := math.Min(1.0, math.Abs(u))
	return s.hullDepth + s.sheerRise*au*au
}

func (s mlngsHullSpec) hullPoint(u, v, side float64) [3]float64 {
	z := u * s.halfLen
	yKeel := s.keelYAt(u)
	yGun := s.gunwaleYAt(u)
	y := yKeel + (yGun-yKeel)*v
	hb := s.halfBeamAt(u)
	// Clinker belly curve: wider bilge toward mid-height, slight outward flare at gunwale.
	xProfile := math.Pow(math.Max(0, v), s.bilgeExp)
	x := side * hb * xProfile
	return [3]float64{x, y, z}
}

func mlngsBuild(opts mlngsOptions) (*scenemodel.Built, mlngsReport, error) {
	if !mlngsValidStyle(opts.Style) {
		return nil, mlngsReport{}, fmt.Errorf("gen mesh longship: invalid style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width <= 0 {
		return nil, mlngsReport{}, fmt.Errorf("gen mesh longship: invalid width %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth <= 0 {
		return nil, mlngsReport{}, fmt.Errorf("gen mesh longship: invalid depth %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height <= 0 {
		return nil, mlngsReport{}, fmt.Errorf("gen mesh longship: invalid height %v", opts.Height)
	}
	if math.IsNaN(opts.Sail) || math.IsInf(opts.Sail, 0) || opts.Sail < 0 || opts.Sail > 1 {
		return nil, mlngsReport{}, fmt.Errorf("gen mesh longship: invalid sail %v", opts.Sail)
	}

	b := &mlngsBuilders{
		oakHull:     &mlngsSubmesh{},
		oakDeck:     &mlngsSubmesh{},
		carvedWood:  &mlngsSubmesh{},
		iron:        &mlngsSubmesh{},
		rope:        &mlngsSubmesh{},
		sailPrimary: &mlngsSubmesh{},
		sailCream:   &mlngsSubmesh{},
		shieldRed:   &mlngsSubmesh{},
		shieldGold:  &mlngsSubmesh{},
	}
	rng := mlngsNewRNG(opts.Seed)
	spec := mlngsMakeHullSpec(opts)

	// Core ship architecture shared across all Norse longship variants.
	mlngsBuildClinkerHull(b, spec, opts, rng)
	mlngsBuildDeckAndFrames(b, spec, opts, rng)
	bowTip, sternTip := mlngsBuildStemAndStern(b, spec, opts, rng)
	mlngsBuildSteeringOar(b, spec, opts)
	mlngsBuildMastSailRigging(b, spec, opts, bowTip, sternTip, rng)

	if opts.Shields {
		mlngsBuildShieldRacks(b, spec, opts, rng)
	}

	// Style-specific details.
	switch opts.Style {
	case "drakkar":
		mlngsBuildDrakkarDetails(b, spec, rng)
	case "knarr":
		mlngsBuildKnarrCargo(b, spec, rng)
	case "snekkja":
		mlngsBuildSnekkjaDetails(b, spec, rng)
	}

	allSubs := []*mlngsSubmesh{
		b.oakHull, b.oakDeck, b.carvedWood, b.iron, b.rope,
		b.sailPrimary, b.sailCream, b.shieldRed, b.shieldGold,
	}

	// Ground cleanly so boundsMin.Y == 0.
	minY := math.Inf(1)
	for _, s := range allSubs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		shiftY := float32(-minY)
		for _, s := range allSubs {
			for i := range s.positions {
				s.positions[i].Y += shiftY
			}
		}
	}

	// Style-tuned PBR palette (sRGB -> linear).
	oakHullRGB := mlngsSRGB3(0.24, 0.16, 0.10)
	oakDeckRGB := mlngsSRGB3(0.48, 0.34, 0.21)
	carvedRGB := mlngsSRGB3(0.32, 0.18, 0.11)
	ironRGB := mlngsSRGB3(0.24, 0.25, 0.28)
	ropeRGB := mlngsSRGB3(0.58, 0.49, 0.34)
	sailPrimaryRGB := mlngsSRGB3(0.68, 0.14, 0.12) // Viking crimson red
	sailCreamRGB := mlngsSRGB3(0.86, 0.81, 0.70)   // Unbleached wool cream
	shieldRedRGB := mlngsSRGB3(0.66, 0.15, 0.13)
	shieldGoldRGB := mlngsSRGB3(0.79, 0.59, 0.18)

	switch opts.Style {
	case "knarr":
		oakHullRGB = mlngsSRGB3(0.28, 0.19, 0.12)
		oakDeckRGB = mlngsSRGB3(0.52, 0.38, 0.24)
		sailPrimaryRGB = mlngsSRGB3(0.58, 0.31, 0.16) // Ochre-rust merchant wool
		shieldRedRGB = mlngsSRGB3(0.55, 0.20, 0.15)
		shieldGoldRGB = mlngsSRGB3(0.22, 0.42, 0.46) // Sea-teal trade shields
	case "snekkja":
		oakHullRGB = mlngsSRGB3(0.20, 0.14, 0.10)
		carvedRGB = mlngsSRGB3(0.26, 0.15, 0.10)
		sailPrimaryRGB = mlngsSRGB3(0.16, 0.28, 0.48) // Norse deep indigo sail
		shieldRedRGB = mlngsSRGB3(0.58, 0.14, 0.14)
		shieldGoldRGB = mlngsSRGB3(0.82, 0.66, 0.22)
	}

	makeMat := func(name string, rgb [3]float64, rough, metal float32) scenemodel.Material {
		return scenemodel.Material{
			Name:        name,
			DoubleSided: name == "longship_iron" || name == "longship_oak_deck" || name == "longship_oak_hull" || name == "longship_sail_primary", // seen from both sides
			BaseColor:   math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1},
			Roughness:   rough,
			Metallic:    metal,
		}
	}

	type mlngsSlot struct {
		sub *mlngsSubmesh
		mat scenemodel.Material
	}
	slots := []mlngsSlot{
		{b.oakHull, makeMat("longship_oak_hull", oakHullRGB, 0.78, 0.02)},
		{b.oakDeck, makeMat("longship_oak_deck", oakDeckRGB, 0.72, 0.01)},
		{b.carvedWood, makeMat("longship_carved_wood", carvedRGB, 0.58, 0.04)},
		{b.iron, makeMat("longship_iron", ironRGB, 0.40, 0.86)},
		{b.rope, makeMat("longship_rope", ropeRGB, 0.92, 0.0)},
		{b.sailPrimary, makeMat("longship_sail_primary", sailPrimaryRGB, 0.88, 0.0)},
		{b.sailCream, makeMat("longship_sail_cream", sailCreamRGB, 0.88, 0.0)},
		{b.shieldRed, makeMat("longship_shield_red", shieldRedRGB, 0.62, 0.03)},
		{b.shieldGold, makeMat("longship_shield_gold", shieldGoldRGB, 0.50, 0.18)},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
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
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("longship")
	if err := root.AddChild(node); err != nil {
		return nil, mlngsReport{}, fmt.Errorf("gen mesh longship: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"longship": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "longship",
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

	rep := mlngsReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Shields:   opts.Shields,
		Sail:      opts.Sail,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mlngsCleanVec3(bMin),
		BoundsMax: mlngsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlngsWriteGLB(outPath string, opts mlngsOptions) (mlngsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlngsReport{}, errors.New("gen mesh longship: output path is required")
	}

	built, rep, err := mlngsBuild(opts)
	if err != nil {
		return mlngsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlngsReport{}, fmt.Errorf("gen mesh longship: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlngsReport{}, fmt.Errorf("gen mesh longship: mkdir: %w", err)
	}
	if err := mlngsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlngsReport{}, fmt.Errorf("gen mesh longship: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Hull, Clinker Strakes, Keel & Gunwale
// -----------------------------------------------------------------------------

func mlngsBuildClinkerHull(b *mlngsBuilders, s mlngsHullSpec, opts mlngsOptions, rng *mlngsRNG) {
	const uSegs = 24
	const strakes = 6
	plankThick := math.Max(0.045, s.halfBeam*0.032)
	lapStep := plankThick * 0.55

	// Outer clinker-planked strakes with stepped lapstrake overlap on both sides.
	for _, side := range []float64{-1, 1} {
		for st := 0; st < strakes; st++ {
			v0 := float64(st) / float64(strakes)
			v1 := float64(st+1) / float64(strakes)
			lapOut := float64(st) * lapStep * 0.35

			for iu := 0; iu < uSegs; iu++ {
				u0 := -1.0 + 2.0*float64(iu)/float64(uSegs)
				u1 := -1.0 + 2.0*float64(iu+1)/float64(uSegs)

				p00 := s.hullPoint(u0, v0, side)
				p01 := s.hullPoint(u0, v1, side)
				p11 := s.hullPoint(u1, v1, side)
				p10 := s.hullPoint(u1, v0, side)

				// Slight clinker overlap outward on lower edge of each strake.
				p00[0] += side * (lapOut + lapStep*0.45)
				p10[0] += side * (lapOut + lapStep*0.45)
				p01[0] += side * lapOut
				p11[0] += side * lapOut

				// Subtle organic timber plank jitter.
				jit := (rng.float64() - 0.5) * plankThick * 0.14
				p00[0] += side * jit
				p10[0] += side * jit

				// Outer face winding depends on side so normals point outward.
				if side > 0 {
					b.oakHull.addQuadFlat(p00, p01, p11, p10)
				} else {
					b.oakHull.addQuadFlat(p10, p11, p01, p00)
				}

				// Clinker lap underside ledge connecting strake edge inward.
				if st > 0 {
					in0 := [3]float64{p00[0] - side*lapStep*0.55, p00[1], p00[2]}
					in1 := [3]float64{p10[0] - side*lapStep*0.55, p10[1], p10[2]}
					if side > 0 {
						b.oakHull.addQuadFlat(in0, p00, p10, in1)
					} else {
						b.oakHull.addQuadFlat(in1, p10, p00, in0)
					}
				}
			}
		}

		// Inner hull planking lining (inward-facing) so open cockpit has solid interior walls.
		const innerSegs = 4
		for iv := 0; iv < innerSegs; iv++ {
			v0 := float64(iv) / float64(innerSegs)
			v1 := float64(iv+1) / float64(innerSegs)
			for iu := 0; iu < uSegs; iu++ {
				u0 := -1.0 + 2.0*float64(iu)/float64(uSegs)
				u1 := -1.0 + 2.0*float64(iu+1)/float64(uSegs)

				p00 := s.hullPoint(u0, v0, side)
				p01 := s.hullPoint(u0, v1, side)
				p11 := s.hullPoint(u1, v1, side)
				p10 := s.hullPoint(u1, v0, side)

				p00[0] = mlngsShrinkTowardZero(p00[0], plankThick)
				p01[0] = mlngsShrinkTowardZero(p01[0], plankThick)
				p11[0] = mlngsShrinkTowardZero(p11[0], plankThick)
				p10[0] = mlngsShrinkTowardZero(p10[0], plankThick)

				// Inward-facing normals.
				if side > 0 {
					b.oakDeck.addQuadFlat(p10, p11, p01, p00)
				} else {
					b.oakDeck.addQuadFlat(p00, p01, p11, p10)
				}
			}
		}

		// Thick carved gunwale cap rail running bow to stern.
		gunRailPts := make([][3]float64, uSegs+1)
		for iu := 0; iu <= uSegs; iu++ {
			u := -1.0 + 2.0*float64(iu)/float64(uSegs)
			pt := s.hullPoint(u, 1.0, side)
			pt[0] += side * lapStep * 1.1
			pt[1] += plankThick * 0.45
			gunRailPts[iu] = pt
		}
		mlngsAddSweptBeam(b.carvedWood, gunRailPts, plankThick*1.35, plankThick*1.25)

		// Exterior shield-rack rail (meigin-barm) running just below gunwale.
		if opts.Shields {
			rackPts := make([][3]float64, 0, uSegs+1)
			for iu := 0; iu <= uSegs; iu++ {
				u := -1.0 + 2.0*float64(iu)/float64(uSegs)
				if math.Abs(u) > 0.72 {
					continue
				}
				pt := s.hullPoint(u, 0.92, side)
				pt[0] += side * (lapStep*2.2 + plankThick*0.45)
				rackPts = append(rackPts, pt)
			}
			mlngsAddSweptBeam(b.iron, rackPts, plankThick*0.42, plankThick*0.55)
		}
	}

	// Heavy oak keel beam running beneath the hull bottom.
	keelPts := make([][3]float64, uSegs+1)
	keelH := math.Max(0.11, s.hullDepth*0.14)
	keelW := math.Max(0.10, s.halfBeam*0.085)
	for iu := 0; iu <= uSegs; iu++ {
		u := -1.0 + 2.0*float64(iu)/float64(uSegs)
		keelPts[iu] = [3]float64{0, s.keelYAt(u) - keelH*0.35, u * s.halfLen}
	}
	mlngsAddSweptBeam(b.oakHull, keelPts, keelW, keelH)
}

// -----------------------------------------------------------------------------
// Deck Planking, Internal Frames, Mast Partner & Rowing Benches
// -----------------------------------------------------------------------------

func mlngsBuildDeckAndFrames(b *mlngsBuilders, s mlngsHullSpec, opts mlngsOptions, rng *mlngsRNG) {
	const uSegs = 20
	deckThick := math.Max(0.05, s.hullDepth*0.045)

	// Longitudinal deck planking inside hull.
	const plankStrips = 7
	for iu := 0; iu < uSegs; iu++ {
		u0 := -0.92 + 1.84*float64(iu)/float64(uSegs)
		u1 := -0.92 + 1.84*float64(iu+1)/float64(uSegs)
		um := 0.5 * (u0 + u1)

		// Knarr leaves a recessed open cargo hold amidships.
		localDeckFrac := s.deckFrac
		if opts.Style == "knarr" && math.Abs(um) < 0.36 {
			localDeckFrac = 0.22
		}

		y0 := s.keelYAt(u0) + (s.gunwaleYAt(u0)-s.keelYAt(u0))*localDeckFrac
		y1 := s.keelYAt(u1) + (s.gunwaleYAt(u1)-s.keelYAt(u1))*localDeckFrac
		w0 := s.halfBeamAt(u0) * math.Pow(localDeckFrac, s.bilgeExp) * 0.92
		w1 := s.halfBeamAt(u1) * math.Pow(localDeckFrac, s.bilgeExp) * 0.92
		z0, z1 := u0*s.halfLen, u1*s.halfLen

		for ip := 0; ip < plankStrips; ip++ {
			t0 := -1.0 + 2.0*float64(ip)/float64(plankStrips)
			t1 := -1.0 + 2.0*float64(ip+1)/float64(plankStrips)
			gap := 0.015
			t0 += gap
			t1 -= gap
			dy := (rng.float64() - 0.5) * deckThick * 0.12

			a0 := [3]float64{w0 * t0, y0 + dy, z0}
			b0 := [3]float64{w0 * t1, y0 + dy, z0}
			c0 := [3]float64{w1 * t1, y1 + dy, z1}
			d0 := [3]float64{w1 * t0, y1 + dy, z1}
			// Top face (+Y normal).
			b.oakDeck.addQuadFlat(a0, d0, c0, b0)
			// Underside face (-Y normal).
			aB := [3]float64{a0[0], a0[1] - deckThick, a0[2]}
			bB := [3]float64{b0[0], b0[1] - deckThick, b0[2]}
			cB := [3]float64{c0[0], c0[1] - deckThick, c0[2]}
			dB := [3]float64{d0[0], d0[1] - deckThick, d0[2]}
			b.oakDeck.addQuadFlat(aB, dB, cB, bB)
		}
	}

	// Internal curved oak ribs (frames) spaced along hull.
	numFrames := 9
	if opts.Style == "snekkja" {
		numFrames = 11
	}
	ribThick := math.Max(0.055, s.halfBeam*0.032)
	for i := 0; i < numFrames; i++ {
		u := -0.76 + 1.52*float64(i)/float64(numFrames-1)
		pts := make([][3]float64, 0, 9)
		for iv := 4; iv >= 1; iv-- {
			pt := s.hullPoint(u, float64(iv)/4.0, -1)
			pt[0] = mlngsShrinkTowardZero(pt[0], ribThick*1.2)
			pts = append(pts, pt)
		}
		pts = append(pts, [3]float64{0, s.keelYAt(u) + ribThick, u * s.halfLen})
		for iv := 1; iv <= 4; iv++ {
			pt := s.hullPoint(u, float64(iv)/4.0, 1)
			pt[0] = mlngsShrinkTowardZero(pt[0], ribThick*1.2)
			pts = append(pts, pt)
		}
		mlngsAddSweptBeam(b.oakHull, pts, ribThick, ribThick*1.1)
	}

	// Rowing benches (thwarts) spanning port to starboard.
	benchCount := 9
	if opts.Style == "snekkja" {
		benchCount = 11
	} else if opts.Style == "knarr" {
		benchCount = 6
	}
	benchH := math.Max(0.055, s.hullDepth*0.055)
	benchD := math.Max(0.24, s.halfLen*0.034)
	for i := 0; i < benchCount; i++ {
		u := -0.68 + 1.36*float64(i)/float64(benchCount-1)
		// Skip mast partner area amidships; knarr also leaves open cargo hold.
		if math.Abs(u) < 0.09 {
			continue
		}
		if opts.Style == "knarr" && math.Abs(u) < 0.38 {
			continue
		}
		vBench := 0.72
		if opts.Style == "knarr" {
			vBench = 0.66
		}
		pPort := s.hullPoint(u, vBench, -1)
		pStbd := s.hullPoint(u, vBench, 1)
		span := (pStbd[0] - pPort[0]) * 0.94
		if span < 0.3 {
			continue
		}
		mlngsAddBox(b.oakDeck, 0, pPort[1], pPort[2], span, benchH, benchD, 0, 0, 0)
		// Bench knee brackets at port and starboard ends.
		mlngsAddBox(b.oakHull, -span*0.46, pPort[1]-benchH*1.2, pPort[2], benchH*1.4, benchH*2.2, benchD*0.7, 0, 0, 0)
		mlngsAddBox(b.oakHull, span*0.46, pPort[1]-benchH*1.2, pPort[2], benchH*1.4, benchH*2.2, benchD*0.7, 0, 0, 0)
	}

	// Heavy mast partner ("kjerringa" / mast fish) amidships.
	yMidDeck := s.keelYAt(0) + (s.gunwaleYAt(0)-s.keelYAt(0))*s.deckFrac
	if opts.Style == "knarr" {
		yMidDeck = s.keelYAt(0) + (s.gunwaleYAt(0)-s.keelYAt(0))*0.22
	}
	fishW := math.Max(0.45, s.halfBeam*0.36)
	fishH := math.Max(0.22, s.hullDepth*0.24)
	fishL := math.Max(1.2, s.halfLen*0.22)
	mlngsAddBox(b.carvedWood, 0, yMidDeck+fishH*0.5, 0, fishW, fishH, fishL, 0, 0, 0)
	// Iron reinforcement straps across mast partner.
	mlngsAddBox(b.iron, 0, yMidDeck+fishH*0.95, fishL*0.30, fishW*1.04, fishH*0.14, fishL*0.07, 0, 0, 0)
	mlngsAddBox(b.iron, 0, yMidDeck+fishH*0.95, -fishL*0.30, fishW*1.04, fishH*0.14, fishL*0.07, 0, 0, 0)
}

// -----------------------------------------------------------------------------
// Soaring Curved Bow & Stern Posts, Dragon Head Prow & Coiled Tail
// -----------------------------------------------------------------------------

func mlngsBuildStemAndStern(b *mlngsBuilders, s mlngsHullSpec, opts mlngsOptions, rng *mlngsRNG) (bowTip, sternTip [3]float64) {
	_ = rng
	postW := math.Max(0.11, s.halfBeam*0.085)
	postD := math.Max(0.16, s.halfBeam*0.13)

	buildPost := func(dir float64) ([3]float64, [3]float64) {
		const segs = 14
		pts := make([][3]float64, segs+1)
		yBase := s.keelYAt(dir)
		yGun := s.gunwaleYAt(dir)
		zStart := dir * s.halfLen * 0.94
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			// Graceful Norse upward sweep curving slightly outward then curling inward at top.
			y := yBase + (yGun-yBase)*math.Pow(t, 0.72) + s.postRise*math.Pow(t, 1.35)
			sweep := math.Sin(t*math.Pi*0.78)*s.postReach*1.25 - math.Pow(t, 2.6)*s.postReach*0.42
			z := zStart + dir*sweep
			pts[i] = [3]float64{0, y, z}
		}
		mlngsAddTaperedSweptBeam(b.carvedWood, pts, postW, postD, postW*0.62, postD*0.62)
		// Decorative iron stem bands along the post.
		for _, idx := range []int{4, 8, 11} {
			p := pts[idx]
			mlngsAddBox(b.iron, p[0], p[1], p[2], postW*1.12, postW*0.45, postD*1.08, 0, 0, 0)
		}
		return pts[segs], pts[segs-1]
	}

	bowTop, bowPrev := buildPost(1.0)
	sternTop, sternPrev := buildPost(-1.0)

	switch opts.Style {
	case "drakkar":
		mlngsBuildDragonProw(b, bowTop, bowPrev, s)
		mlngsBuildCoiledTailStern(b, sternTop, sternPrev, s)
	case "knarr":
		// Compact traditional upturned scroll finials at bow and stern.
		mlngsBuildScrollFinial(b, bowTop, 1.0, postW*1.1, s.postRise*0.26)
		mlngsBuildScrollFinial(b, sternTop, -1.0, postW*1.1, s.postRise*0.24)
	case "snekkja":
		// Sleek swept wolf/serpent-crest prow and streamlined curved stern finial.
		mlngsBuildSerpentCrestProw(b, bowTop, s)
		mlngsBuildScrollFinial(b, sternTop, -1.0, postW*0.95, s.postRise*0.22)
	}

	return bowTop, sternTop
}

func mlngsBuildDragonProw(b *mlngsBuilders, top, prev [3]float64, s mlngsHullSpec) {
	_ = prev
	scale := math.Max(0.42, math.Min(1.35, s.hullDepth*0.62))
	cx, cy, cz := top[0], top[1], top[2]

	// Arched S-curve dragon neck rising from stempost top.
	neckPts := [][3]float64{
		{cx, cy - 0.08*scale, cz - 0.05*scale},
		{cx, cy + 0.28*scale, cz - 0.14*scale},
		{cx, cy + 0.62*scale, cz + 0.02*scale},
		{cx, cy + 0.84*scale, cz + 0.24*scale},
	}
	mlngsAddTaperedSweptBeam(b.carvedWood, neckPts, 0.24*scale, 0.28*scale, 0.20*scale, 0.24*scale)

	// Carved dorsal mane / crest spines along the back of the dragon neck.
	for i := 0; i < 4; i++ {
		t := float64(i) / 3.0
		sy := cy + (0.14+0.55*t)*scale
		sz := cz + (-0.22+0.12*t)*scale
		mlngsAddBox(b.shieldGold, cx, sy, sz, 0.07*scale, 0.16*scale, 0.22*scale, -0.45, 0, 0)
	}

	// Dragon skull / cranium.
	headY := cy + 0.88*scale
	headZ := cz + 0.36*scale
	mlngsAddBox(b.carvedWood, cx, headY, headZ, 0.28*scale, 0.24*scale, 0.42*scale, 0.10, 0, 0)

	// Upper snout & flared nostrils.
	mlngsAddBox(b.carvedWood, cx, headY+0.02*scale, headZ+0.34*scale, 0.20*scale, 0.14*scale, 0.36*scale, 0.04, 0, 0)
	mlngsAddBox(b.carvedWood, cx, headY+0.07*scale, headZ+0.52*scale, 0.16*scale, 0.10*scale, 0.14*scale, -0.18, 0, 0)

	// Roaring open lower jaw.
	mlngsAddBox(b.carvedWood, cx, headY-0.16*scale, headZ+0.26*scale, 0.18*scale, 0.10*scale, 0.36*scale, 0.34, 0, 0)

	// Carved iron fangs & roaring tongue.
	for _, side := range []float64{-1, 1} {
		mlngsAddBox(b.iron, cx+side*0.075*scale, headY-0.05*scale, headZ+0.44*scale, 0.03*scale, 0.09*scale, 0.03*scale, 0.12, 0, 0)
		mlngsAddBox(b.iron, cx+side*0.065*scale, headY-0.12*scale, headZ+0.38*scale, 0.028*scale, 0.07*scale, 0.028*scale, -0.2, 0, 0)
		// Brow ridges & gilded eyes.
		mlngsAddBox(b.carvedWood, cx+side*0.14*scale, headY+0.11*scale, headZ+0.06*scale, 0.08*scale, 0.07*scale, 0.18*scale, -0.15, side*0.22, 0)
		mlngsAddBox(b.shieldGold, cx+side*0.145*scale, headY+0.05*scale, headZ+0.08*scale, 0.04*scale, 0.06*scale, 0.07*scale, 0, 0, 0)
		// Swept-back dragon horns / ears.
		hornPts := [][3]float64{
			{cx + side*0.11*scale, headY + 0.10*scale, headZ - 0.08*scale},
			{cx + side*0.20*scale, headY + 0.24*scale, headZ - 0.30*scale},
			{cx + side*0.24*scale, headY + 0.36*scale, headZ - 0.54*scale},
		}
		mlngsAddTaperedSweptBeam(b.carvedWood, hornPts, 0.08*scale, 0.08*scale, 0.025*scale, 0.025*scale)
	}
	// Carved crimson tongue inside open jaws.
	mlngsAddBox(b.shieldRed, cx, headY-0.08*scale, headZ+0.34*scale, 0.055*scale, 0.03*scale, 0.26*scale, 0.14, 0, 0)
}

func mlngsBuildCoiledTailStern(b *mlngsBuilders, top, prev [3]float64, s mlngsHullSpec) {
	_ = prev
	scale := math.Max(0.40, math.Min(1.25, s.hullDepth*0.58))
	const steps = 16
	pts := make([][3]float64, steps+1)
	// Tightening spiral coil above the sternpost.
	cx, cy, cz := top[0], top[1]+0.24*scale, top[2]+0.16*scale
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := -math.Pi*0.5 + t*2.45*math.Pi
		rad := (0.44 - 0.32*t) * scale
		y := cy + math.Sin(ang)*rad + 0.12*t*scale
		z := cz - math.Cos(ang)*rad
		pts[i] = [3]float64{cx, y, z}
	}
	mlngsAddTaperedSweptBeam(b.carvedWood, pts, 0.18*scale, 0.20*scale, 0.05*scale, 0.06*scale)
	// Tail fin accent at the coil center.
	end := pts[steps]
	mlngsAddBox(b.shieldGold, end[0], end[1], end[2], 0.05*scale, 0.16*scale, 0.16*scale, 0.4, 0, 0)
}

func mlngsBuildScrollFinial(b *mlngsBuilders, top [3]float64, dir, thick, rad float64) {
	const steps = 10
	pts := make([][3]float64, steps+1)
	cy := top[1] + rad*0.55
	cz := top[2] - dir*rad*0.45
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := -math.Pi*0.5 + t*1.75*math.Pi
		r := rad * (0.65 - 0.42*t)
		pts[i] = [3]float64{top[0], cy + math.Sin(ang)*r, cz + dir*math.Cos(ang)*r}
	}
	mlngsAddTaperedSweptBeam(b.carvedWood, pts, thick, thick*1.15, thick*0.40, thick*0.45)
}

func mlngsBuildSerpentCrestProw(b *mlngsBuilders, top [3]float64, s mlngsHullSpec) {
	scale := math.Max(0.36, math.Min(1.05, s.hullDepth*0.55))
	cx, cy, cz := top[0], top[1], top[2]
	pts := [][3]float64{
		{cx, cy - 0.05*scale, cz},
		{cx, cy + 0.26*scale, cz + 0.10*scale},
		{cx, cy + 0.52*scale, cz + 0.34*scale},
		{cx, cy + 0.44*scale, cz + 0.64*scale},
	}
	mlngsAddTaperedSweptBeam(b.carvedWood, pts, 0.16*scale, 0.20*scale, 0.07*scale, 0.10*scale)
	// Bronze crest ridge along the sleek serpent head.
	mlngsAddBox(b.shieldGold, cx, cy+0.55*scale, cz+0.30*scale, 0.05*scale, 0.14*scale, 0.30*scale, -0.35, 0, 0)
}

// -----------------------------------------------------------------------------
// Starboard Steering Oar (Styri)
// -----------------------------------------------------------------------------

func mlngsBuildSteeringOar(b *mlngsBuilders, s mlngsHullSpec, opts mlngsOptions) {
	_ = opts
	u := -0.62
	mount := s.hullPoint(u, 0.80, 1.0) // starboard (+X) aft quarter
	scale := math.Max(0.7, s.hullDepth*0.85)

	// Heavy wooden boss/fulcrum block bolted to starboard hull.
	bossX := mount[0] + 0.09*scale
	mlngsAddBox(b.carvedWood, bossX, mount[1], mount[2], 0.16*scale, 0.22*scale, 0.28*scale, 0, 0, 0)
	// Iron pivot strap.
	mlngsAddBox(b.iron, bossX+0.07*scale, mount[1], mount[2], 0.04*scale, 0.16*scale, 0.18*scale, 0, 0, 0)

	// Angled steering oar loom dipping downward and aft.
	loomTop := [3]float64{bossX + 0.10*scale, mount[1] + 0.62*scale, mount[2] + 0.24*scale}
	loomBot := [3]float64{bossX + 0.14*scale, math.Max(0.18, s.keelYAt(u)-0.04), mount[2] - 0.62*scale}
	mlngsAddCylinderBetween(b.oakDeck, loomTop, loomBot, 0.055*scale, 0.065*scale, 8)

	// Broad flat steering paddle blade on lower half.
	bladeMid := [3]float64{
		0.35*loomTop[0] + 0.65*loomBot[0],
		0.35*loomTop[1] + 0.65*loomBot[1],
		0.35*loomTop[2] + 0.65*loomBot[2],
	}
	bladeLen := mlngsDist3(loomTop, loomBot) * 0.56
	pitch := math.Atan2(loomTop[2]-loomBot[2], loomTop[1]-loomBot[1])
	mlngsAddBox(b.carvedWood, bladeMid[0], bladeMid[1], bladeMid[2], 0.055*scale, bladeLen, 0.34*scale, pitch, 0, 0)
	// Iron tip reinforcement band on blade.
	mlngsAddBox(b.iron, loomBot[0], loomBot[1]+0.08*scale, loomBot[2]+0.04*scale, 0.065*scale, 0.07*scale, 0.32*scale, pitch, 0, 0)

	// Horizontal tiller handle projecting inboard (-X) over the aft deck.
	tillerEnd := [3]float64{loomTop[0] - 0.85*scale, loomTop[1] - 0.05*scale, loomTop[2]}
	mlngsAddCylinderBetween(b.carvedWood, loomTop, tillerEnd, 0.042*scale, 0.032*scale, 8)
}

// -----------------------------------------------------------------------------
// Mast, Yardarm, Billowing Square Striped Sail & Standing Rigging
// -----------------------------------------------------------------------------

func mlngsBuildMastSailRigging(b *mlngsBuilders, s mlngsHullSpec, opts mlngsOptions, bowTip, sternTip [3]float64, rng *mlngsRNG) {
	yKeel0 := s.keelYAt(0)
	mastTopY := yKeel0 + s.mastHeight
	mastBaseR := math.Max(0.09, s.halfBeam*0.072)
	mastTopR := mastBaseR * 0.52

	// Central tapered pine mast.
	mlngsAddCylinderBetween(b.oakDeck, [3]float64{0, yKeel0 + 0.12, 0}, [3]float64{0, mastTopY, 0}, mastBaseR, mastTopR, 12)

	// Iron mast collar rings and masthead halyard cap.
	for _, frac := range []float64{0.25, 0.55, 0.84, 0.96} {
		ry := yKeel0 + s.mastHeight*frac
		rr := mastBaseR + (mastTopR-mastBaseR)*frac
		mlngsAddCylinderBetween(b.iron, [3]float64{0, ry - 0.04, 0}, [3]float64{0, ry + 0.04, 0}, rr*1.12, rr*1.12, 10)
	}
	mlngsAddBox(b.carvedWood, 0, mastTopY+mastTopR*0.6, 0, mastTopR*2.4, mastTopR*1.6, mastTopR*2.4, 0, 0, 0)

	// Yardarm position adjusts with sail deployment factor.
	yardLowY := yKeel0 + s.hullDepth*1.65 + s.mastHeight*0.18
	yardHighY := yKeel0 + s.mastHeight*0.84
	yardY := yardLowY + (yardHighY-yardLowY)*opts.Sail
	yardZ := mastBaseR * 1.45 // slung just forward of the mast
	yardHalf := s.yardSpan * 0.5
	yardR := mastBaseR * 0.62

	// Tapered horizontal yardarm (two halves tapering from center to tips).
	mlngsAddCylinderBetween(b.oakDeck, [3]float64{0, yardY, yardZ}, [3]float64{-yardHalf, yardY, yardZ}, yardR, yardR*0.48, 10)
	mlngsAddCylinderBetween(b.oakDeck, [3]float64{0, yardY, yardZ}, [3]float64{yardHalf, yardY, yardZ}, yardR, yardR*0.48, 10)
	// Iron parrel / yardarm sling collar at center.
	mlngsAddBox(b.iron, 0, yardY, yardZ*0.5, yardR*2.6, yardR*2.2, yardZ*1.3, 0, 0, 0)

	// Square striped wool sail modulated by opts.Sail in [0, 1].
	if opts.Sail > 0.05 {
		mlngsBuildBillowingSail(b, s, opts, yardY, yardZ, yardHalf, rng)
	}
	if opts.Sail < 0.35 {
		// Furled / reefed wool sail bundle lashed beneath yardarm.
		furlR := yardR * (1.85 - opts.Sail*1.8)
		mlngsAddCylinderBetween(b.sailCream,
			[3]float64{-yardHalf * 0.88, yardY - yardR*1.25, yardZ},
			[3]float64{yardHalf * 0.88, yardY - yardR*1.25, yardZ},
			furlR, furlR, 10)
		// Rope lashing gaskets around furled sail.
		const gaskets = 7
		for i := 0; i < gaskets; i++ {
			fx := -yardHalf*0.78 + 2.0*yardHalf*0.78*float64(i)/float64(gaskets-1)
			mlngsAddCylinderBetween(b.rope,
				[3]float64{fx - 0.03, yardY - yardR*1.25, yardZ},
				[3]float64{fx + 0.03, yardY - yardR*1.25, yardZ},
				furlR*1.12, furlR*1.12, 8)
		}
	}

	// Standing rope rigging: forestay, backstay, shrouds, yardarm lifts & braces.
	ropeR := math.Max(0.018, mastBaseR*0.18)
	stayAnchorY := mastTopY - s.mastHeight*0.05
	mastAnchor := [3]float64{0, stayAnchorY, 0}

	// Forestay to bow stempost.
	bowAnchor := [3]float64{0, bowTip[1] - s.postRise*0.22, bowTip[2] - s.postReach*0.15}
	mlngsAddCylinderBetween(b.rope, mastAnchor, bowAnchor, ropeR, ropeR, 6)

	// Backstay to sternpost.
	sternAnchor := [3]float64{0, sternTip[1] - s.postRise*0.22, sternTip[2] + s.postReach*0.15}
	mlngsAddCylinderBetween(b.rope, mastAnchor, sternAnchor, ropeR, ropeR, 6)

	// Port & starboard shrouds (3 pairs for knarr/drakkar, 2 for snekkja).
	shroudUs := []float64{-0.18, -0.02, 0.14}
	if opts.Style == "snekkja" {
		shroudUs = []float64{-0.14, 0.10}
	}
	for _, side := range []float64{-1, 1} {
		for _, u := range shroudUs {
			gPt := s.hullPoint(u, 1.0, side)
			mlngsAddCylinderBetween(b.rope, mastAnchor, gPt, ropeR*0.85, ropeR*0.85, 6)
		}
		// Yardarm lift from masthead to yardarm tips.
		yardTip := [3]float64{side * yardHalf * 0.90, yardY, yardZ}
		mlngsAddCylinderBetween(b.rope, [3]float64{0, mastTopY - 0.08, 0}, yardTip, ropeR*0.72, ropeR*0.72, 6)
		// Running brace from yardarm tip back to aft gunwale cleat.
		braceAnchor := s.hullPoint(-0.46, 1.0, side)
		mlngsAddCylinderBetween(b.rope, yardTip, braceAnchor, ropeR*0.68, ropeR*0.68, 6)
	}
}

func mlngsBuildBillowingSail(b *mlngsBuilders, s mlngsHullSpec, opts mlngsOptions, yardY, yardZ, yardHalf float64, rng *mlngsRNG) {
	const stripes = 7
	const rows = 10
	const colsPerStripe = 2
	totalCols := stripes * colsPerStripe

	sailW := yardHalf * 1.84
	maxDrop := (yardY - (s.hullDepth*1.25 + s.keelYAt(0))) * 0.92
	if maxDrop < 0.6 {
		maxDrop = 0.6
	}
	sailH := maxDrop * (0.28 + 0.72*opts.Sail)
	billowAmp := sailW * (0.09 + 0.20*opts.Sail)
	thick := math.Max(0.022, sailW*0.005)
	windSkew := (rng.float64() - 0.5) * sailW * 0.02

	grid := make([][][3]float64, rows+1)
	for ir := 0; ir <= rows; ir++ {
		v := float64(ir) / float64(rows) // 0 at yardarm top, 1 at sail foot
		grid[ir] = make([][3]float64, totalCols+1)
		for ic := 0; ic <= totalCols; ic++ {
			u := -1.0 + 2.0*float64(ic)/float64(totalCols) // -1..+1
			// Gentle trapezoid flare toward sail foot.
			x := u * (sailW * 0.5) * (1.0 + 0.07*v)
			// Catenary arch along the bottom foot so helmsman can see under the sail.
			footArch := 0.08 * sailH * v * (1.0 - u*u)
			y := yardY - 0.05 - v*sailH + footArch
			// Wind billow forward (+Z), peaking mid-belly.
			belly := math.Sin(v*math.Pi) * math.Cos(u*math.Pi*0.46)
			z := yardZ + belly*billowAmp + windSkew*v*u
			grid[ir][ic] = [3]float64{x, y, z}
		}
	}

	// Build front and back faces per vertical stripe for clean double-sided rendering.
	for st := 0; st < stripes; st++ {
		sub := b.sailPrimary
		if st%2 == 1 {
			sub = b.sailCream
		}
		cStart := st * colsPerStripe
		cEnd := cStart + colsPerStripe
		for ir := 0; ir < rows; ir++ {
			for ic := cStart; ic < cEnd; ic++ {
				p00 := grid[ir][ic]
				p10 := grid[ir+1][ic]
				p11 := grid[ir+1][ic+1]
				p01 := grid[ir][ic+1]

				// Front face (+Z).
				sub.addQuadFlat(p00, p10, p11, p01)
				// Back face (-Z offset by cloth thickness).
				b00 := [3]float64{p00[0], p00[1], p00[2] - thick}
				b10 := [3]float64{p10[0], p10[1], p10[2] - thick}
				b11 := [3]float64{p11[0], p11[1], p11[2] - thick}
				b01 := [3]float64{p01[0], p01[1], p01[2] - thick}
				sub.addQuadFlat(b01, b11, b10, b00)
			}
		}
	}

	// Lower sheet ropes anchoring the sail clews (bottom corners) to mid-aft gunwales.
	ropeR := math.Max(0.015, s.halfBeam*0.012)
	clewPort := grid[rows][0]
	clewStbd := grid[rows][totalCols]
	mlngsAddCylinderBetween(b.rope, clewPort, s.hullPoint(-0.26, 1.0, -1), ropeR, ropeR, 6)
	mlngsAddCylinderBetween(b.rope, clewStbd, s.hullPoint(-0.26, 1.0, 1), ropeR, ropeR, 6)
}

// -----------------------------------------------------------------------------
// Painted Round Bossed Shields along Gunwale Rails
// -----------------------------------------------------------------------------

func mlngsBuildShieldRacks(b *mlngsBuilders, s mlngsHullSpec, opts mlngsOptions, rng *mlngsRNG) {
	shieldR := math.Max(0.28, math.Min(0.48, s.hullDepth*0.36))
	shieldThick := shieldR * 0.12

	// Determine shield u-positions based on style.
	var us []float64
	switch opts.Style {
	case "drakkar":
		// Full war-longship shield rack along both sides.
		const n = 11
		for i := 0; i < n; i++ {
			us = append(us, -0.64+1.28*float64(i)/float64(n-1))
		}
	case "knarr":
		// Fewer shields mounted fore and aft of the central cargo hold.
		us = []float64{-0.62, -0.49, 0.49, 0.62}
	case "snekkja":
		// Sleek midship shield bank.
		const n = 8
		for i := 0; i < n; i++ {
			us = append(us, -0.54+1.08*float64(i)/float64(n-1))
		}
	}

	for _, side := range []float64{-1, 1} {
		for idx, u := range us {
			pt := s.hullPoint(u, 0.94, side)
			// Compute local hull tangent in XZ so shield follows the curved gunwale.
			ptFwd := s.hullPoint(math.Min(0.95, u+0.03), 0.94, side)
			ptAft := s.hullPoint(math.Max(-0.95, u-0.03), 0.94, side)
			dz := ptFwd[2] - ptAft[2]
			dx := ptFwd[0] - ptAft[0]
			yaw := math.Atan2(dx, dz)

			// Slight outward offset beyond gunwale rail.
			cx := pt[0] + side*(shieldThick*1.6+0.06)
			cy := pt[1] + shieldR*0.18 + (rng.float64()-0.5)*0.02
			cz := pt[2]

			faceSub := b.shieldRed
			if (idx+int(opts.Seed&1))%2 == 1 {
				faceSub = b.shieldGold
			}
			mlngsAddRoundShield(faceSub, b.iron, cx, cy, cz, shieldR, shieldThick, side, yaw)
		}
	}
}

func mlngsAddRoundShield(faceSub, ironSub *mlngsSubmesh, cx, cy, cz, radius, thick, side, yaw float64) {
	const segs = 12
	// Local frame: normal along +X*side, rotated around Y by yaw.
	// Slight outward tilt (roll) to match flared clinker gunwale.
	roll := -side * 0.14
	xf := func(lx, ly, lz float64) [3]float64 {
		q := mlngsRotateEuler([3]float64{lx, ly, lz}, 0, yaw, roll)
		return [3]float64{cx + q[0], cy + q[1], cz + q[2]}
	}

	halfT := thick * 0.5
	outX := side * halfT
	inX := -side * halfT

	outerRing := make([][3]float64, segs)
	innerRing := make([][3]float64, segs)
	rimOuter := make([][3]float64, segs)
	rimInner := make([][3]float64, segs)

	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		cyL := math.Sin(ang) * radius
		czL := math.Cos(ang) * radius
		outerRing[i] = xf(outX, cyL, czL)
		innerRing[i] = xf(inX, cyL, czL)
		rimOuter[i] = xf(outX*1.15, cyL*1.04, czL*1.04)
		rimInner[i] = xf(inX*1.15, cyL*1.04, czL*1.04)
	}

	cOut := xf(outX, 0, 0)
	cIn := xf(inX, 0, 0)

	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		if side > 0 {
			faceSub.addTriFlat(cOut, outerRing[next], outerRing[i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
			faceSub.addTriFlat(cIn, innerRing[i], innerRing[next], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
			// Iron rim band around shield circumference.
			ironSub.addQuadFlat(rimInner[i], rimOuter[i], rimOuter[next], rimInner[next])
		} else {
			faceSub.addTriFlat(cOut, outerRing[i], outerRing[next], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
			faceSub.addTriFlat(cIn, innerRing[next], innerRing[i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
			ironSub.addQuadFlat(rimOuter[i], rimInner[i], rimInner[next], rimOuter[next])
		}
	}

	// Central hemispherical/conical iron boss (umbo).
	bossR := radius * 0.26
	bossH := thick * 1.45
	bossBase := make([][3]float64, 8)
	bossApex := xf(outX+side*bossH, 0, 0)
	for i := 0; i < 8; i++ {
		ang := float64(i) / 8.0 * 2 * math.Pi
		bossBase[i] = xf(outX, math.Sin(ang)*bossR, math.Cos(ang)*bossR)
	}
	for i := 0; i < 8; i++ {
		next := (i + 1) % 8
		if side > 0 {
			ironSub.addTriFlat(bossApex, bossBase[next], bossBase[i], [2]float64{0.5, 1}, [2]float64{1, 0}, [2]float64{0, 0})
		} else {
			ironSub.addTriFlat(bossApex, bossBase[i], bossBase[next], [2]float64{0.5, 1}, [2]float64{0, 0}, [2]float64{1, 0})
		}
	}
}

// -----------------------------------------------------------------------------
// Style-Specific Details: Drakkar, Knarr Cargo, Snekkja Oar Bank & Raven Pennant
// -----------------------------------------------------------------------------

func mlngsBuildDrakkarDetails(b *mlngsBuilders, s mlngsHullSpec, rng *mlngsRNG) {
	// Stowed wooden war oars lashed neatly along port and starboard inner gunwales.
	oarLen := math.Min(s.halfLen*0.72, s.halfBeam*2.8)
	oarR := math.Max(0.024, s.halfBeam*0.015)
	for _, side := range []float64{-1, 1} {
		for k := 0; k < 2; k++ {
			u0 := -0.45 + float64(k)*0.22
			pA := s.hullPoint(u0, 0.84, side)
			pB := s.hullPoint(u0+0.48, 0.84, side)
			pA[0] = mlngsShrinkTowardZero(pA[0], 0.14+float64(k)*0.07)
			pB[0] = mlngsShrinkTowardZero(pB[0], 0.14+float64(k)*0.07)
			pA[1] += 0.06
			pB[1] += 0.06
			mlngsAddCylinderBetween(b.oakDeck, pA, pB, oarR, oarR*0.85, 6)
			// Flat paddle tip.
			mlngsAddBox(b.oakDeck, pB[0], pB[1], pB[2], oarR*1.4, oarR*4.2, oarLen*0.16, 0, 0, 0)
		}
	}

	// Forged iron Norse anchor resting near the foredeck.
	pBow := s.hullPoint(0.68, 0.65, -0.4)
	aScale := math.Max(0.45, s.hullDepth*0.42)
	ax, ay, az := pBow[0], pBow[1]+0.16*aScale, pBow[2]
	mlngsAddBox(b.iron, ax, ay, az, 0.09*aScale, 0.09*aScale, 0.85*aScale, 0.12, 0.25, 0)
	// Wooden anchor stock & curved iron flukes.
	mlngsAddBox(b.oakHull, ax, ay+0.04*aScale, az+0.32*aScale, 0.65*aScale, 0.09*aScale, 0.10*aScale, 0, 0.25, 0)
	mlngsAddBox(b.iron, ax, ay-0.02*aScale, az-0.36*aScale, 0.56*aScale, 0.07*aScale, 0.12*aScale, 0, 0.25, 0)
	_ = rng
}

func mlngsBuildKnarrCargo(b *mlngsBuilders, s mlngsHullSpec, rng *mlngsRNG) {
	// Recessed midship cargo hold floor height.
	yHold := s.keelYAt(0) + (s.gunwaleYAt(0)-s.keelYAt(0))*0.24
	holdW := s.halfBeam * 0.72
	holdL := s.halfLen * 0.34

	// Framed wooden cargo crates stacked in the central hold.
	crateSpecs := [][6]float64{
		// cx, cz, sx, sy, sz, yaw
		{-holdW * 0.42, -holdL * 0.45, holdW * 0.54, s.hullDepth * 0.44, holdL * 0.52, 0.08},
		{holdW * 0.38, -holdL * 0.38, holdW * 0.50, s.hullDepth * 0.40, holdL * 0.48, -0.06},
		{-holdW * 0.34, holdL * 0.42, holdW * 0.52, s.hullDepth * 0.42, holdL * 0.50, -0.05},
		{0.02, -holdL * 0.36, holdW * 0.46, s.hullDepth * 0.34, holdL * 0.42, 0.14}, // stacked upper crate
	}
	for i, c := range crateSpecs {
		cy := yHold + c[3]*0.5
		if i == 3 {
			cy += s.hullDepth * 0.41
		}
		yaw := c[5] + (rng.float64()-0.5)*0.08
		mlngsAddCargoCrate(b.oakDeck, b.oakHull, c[0], cy, c[1], c[2], c[3], c[4], yaw)
	}

	// Banded oak cargo barrels clustered on the starboard forward side of the hold.
	barrelR := math.Max(0.22, math.Min(0.42, holdW*0.24))
	barrelH := math.Max(0.50, s.hullDepth*0.48)
	barrelCoords := [][2]float64{
		{holdW * 0.44, holdL * 0.36},
		{holdW * 0.14, holdL * 0.56},
		{holdW * 0.48, holdL * 0.04},
	}
	for _, bc := range barrelCoords {
		mlngsAddCargoBarrel(b.oakHull, b.iron, bc[0], yHold, bc[1], barrelR, barrelH)
	}

	// Lashed wool/cloth trade bales and hemp tie-down ropes across the hold.
	mlngsAddBox(b.sailCream, -holdW*0.36, yHold+s.hullDepth*0.58, holdL*0.40, holdW*0.44, s.hullDepth*0.26, holdL*0.42, 0, 0.12, 0)
	ropeR := math.Max(0.020, s.halfBeam*0.012)
	for _, uz := range []float64{-0.22, 0.0, 0.22} {
		pL := s.hullPoint(uz, 0.95, -1)
		pR := s.hullPoint(uz, 0.95, 1)
		pMid := [3]float64{0, yHold + s.hullDepth*0.80, uz * s.halfLen}
		mlngsAddCylinderBetween(b.rope, pL, pMid, ropeR, ropeR, 6)
		mlngsAddCylinderBetween(b.rope, pMid, pR, ropeR, ropeR, 6)
	}
}

func mlngsAddCargoCrate(woodSub, trimSub *mlngsSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	mlngsAddBox(woodSub, cx, cy, cz, sx, sy, sz, 0, yaw, 0)
	// Corner frame battens along top and bottom edges.
	frameT := math.Min(sx, sy) * 0.12
	mlngsAddBox(trimSub, cx, cy+sy*0.46, cz, sx*1.04, frameT, sz*1.04, 0, yaw, 0)
	mlngsAddBox(trimSub, cx, cy-sy*0.46, cz, sx*1.04, frameT, sz*1.04, 0, yaw, 0)
}

func mlngsAddCargoBarrel(woodSub, ironSub *mlngsSubmesh, cx, yBot, cz, r, h float64) {
	const segs = 10
	// Bulged barrel built from lower, belly, and upper tapered cylinders.
	mlngsAddCylinderBetween(woodSub, [3]float64{cx, yBot, cz}, [3]float64{cx, yBot + h*0.5, cz}, r*0.86, r, segs)
	mlngsAddCylinderBetween(woodSub, [3]float64{cx, yBot + h*0.5, cz}, [3]float64{cx, yBot + h, cz}, r, r*0.86, segs)
	// Forged iron barrel hoops.
	for _, frac := range []float64{0.18, 0.50, 0.82} {
		hr := r * (0.90 + 0.11*math.Sin(frac*math.Pi))
		y := yBot + h*frac
		mlngsAddCylinderBetween(ironSub, [3]float64{cx, y - h*0.035, cz}, [3]float64{cx, y + h*0.035, cz}, hr*1.03, hr*1.03, segs)
	}
}

func mlngsBuildSnekkjaDetails(b *mlngsBuilders, s mlngsHullSpec, rng *mlngsRNG) {
	// Extended raiding oar bank protruding from port and starboard oarports.
	const pairs = 7
	oarOutLen := math.Max(1.8, s.halfBeam*1.55)
	oarR := math.Max(0.026, s.halfBeam*0.017)

	for _, side := range []float64{-1, 1} {
		for i := 0; i < pairs; i++ {
			u := -0.52 + 1.04*float64(i)/float64(pairs-1)
			portPt := s.hullPoint(u, 0.88, side)
			// Inboard handle end resting near center thwart.
			inPt := [3]float64{portPt[0] * 0.28, portPt[1] + 0.08, portPt[2] + 0.18}
			// Outboard swept blade end angled slightly downward and aft.
			jitter := (rng.float64() - 0.5) * 0.06
			outPt := [3]float64{
				portPt[0] + side*oarOutLen,
				math.Max(0.16, portPt[1]-s.hullDepth*0.62+jitter),
				portPt[2] - oarOutLen*0.28,
			}
			mlngsAddCylinderBetween(b.oakDeck, inPt, outPt, oarR*0.95, oarR*0.72, 6)

			// Broad flat oar blade near outboard tip.
			bladeCenter := [3]float64{
				0.22*portPt[0] + 0.78*outPt[0],
				0.22*portPt[1] + 0.78*outPt[1],
				0.22*portPt[2] + 0.78*outPt[2],
			}
			dx := outPt[0] - inPt[0]
			dy := outPt[1] - inPt[1]
			dz := outPt[2] - inPt[2]
			yaw := math.Atan2(dx, dz)
			horiz := math.Sqrt(dx*dx + dz*dz)
			pitch := -math.Atan2(dy, horiz)
			mlngsAddBox(b.carvedWood, bladeCenter[0], bladeCenter[1], bladeCenter[2], oarR*1.4, oarR*5.5, oarOutLen*0.32, pitch, yaw, 0)
		}
	}

	// Masthead gilded raven weathervane & streaming Norse raven pennant.
	yTop := s.keelYAt(0) + s.mastHeight
	penL := math.Max(1.2, s.yardSpan*0.32)
	penH := math.Max(0.32, penL*0.26)
	// Bronze/gold Norse weathervane bracket at masthead.
	mlngsAddBox(b.shieldGold, 0, yTop+penH*0.28, 0.08, 0.04, penH*0.55, penL*0.28, 0, 0, 0)
	// Streaming swallowtail pennant flying aft (-Z) in the wind.
	const pSegs = 8
	for i := 0; i < pSegs; i++ {
		t0 := float64(i) / float64(pSegs)
		t1 := float64(i+1) / float64(pSegs)
		z0 := -t0 * penL
		z1 := -t1 * penL
		x0 := math.Sin(t0*math.Pi*2.0) * penH * 0.22
		x1 := math.Sin(t1*math.Pi*2.0) * penH * 0.22
		h0 := penH * (1.0 - 0.72*t0)
		h1 := penH * (1.0 - 0.72*t1)
		yc := yTop + penH*0.30

		a0 := [3]float64{x0, yc - h0*0.5, z0}
		b0 := [3]float64{x0, yc + h0*0.5, z0}
		c0 := [3]float64{x1, yc + h1*0.5, z1}
		d0 := [3]float64{x1, yc - h1*0.5, z1}

		sub := b.shieldRed
		if i%2 == 1 {
			sub = b.shieldGold
		}
		// Double-sided pennant cloth.
		sub.addQuadFlat(a0, b0, c0, d0)
		sub.addQuadFlat(d0, c0, b0, a0)
	}
}

// -----------------------------------------------------------------------------
// Geometry Primitives
// -----------------------------------------------------------------------------

type mlngsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mlngsSubmesh) addTriFlat(a, b, c [3]float64, uva, uvb, uvc [2]float64) {
	abx, aby, abz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	acx, acy, acz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	nx := aby*acz - abz*acy
	ny := abz*acx - abx*acz
	nz := abx*acy - aby*acx
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-12 {
		return
	}
	inv := 1.0 / nLen
	n := math3d.Vec3{X: float32(nx * inv), Y: float32(ny * inv), Z: float32(nz * inv)}

	base := uint32(len(s.positions))
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	s.normals = append(s.normals, n, n, n)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvb[0]), Y: float32(uvb[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mlngsSubmesh) addQuadFlat(a, b, c, d [3]float64) {
	uLen := mlngsDist3(a, d)
	vLen := mlngsDist3(a, b)
	if uLen < 1e-6 {
		uLen = 1
	}
	if vLen < 1e-6 {
		vLen = 1
	}
	uva := [2]float64{0, 0}
	uvb := [2]float64{0, vLen}
	uvc := [2]float64{uLen, vLen}
	uvd := [2]float64{uLen, 0}
	s.addTriFlat(a, b, c, uva, uvb, uvc)
	s.addTriFlat(a, c, d, uva, uvc, uvd)
}

func mlngsAddBox(sub *mlngsSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	local := [8][3]float64{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	var v [8][3]float64
	for i, p := range local {
		q := mlngsRotateEuler(p, rx, ry, rz)
		v[i] = [3]float64{cx + q[0], cy + q[1], cz + q[2]}
	}
	sub.addQuadFlat(v[4], v[5], v[6], v[7]) // +Z
	sub.addQuadFlat(v[1], v[0], v[3], v[2]) // -Z
	sub.addQuadFlat(v[5], v[1], v[2], v[6]) // +X
	sub.addQuadFlat(v[0], v[4], v[7], v[3]) // -X
	sub.addQuadFlat(v[7], v[6], v[2], v[3]) // +Y
	sub.addQuadFlat(v[0], v[1], v[5], v[4]) // -Y
}

func mlngsAddSweptBeam(sub *mlngsSubmesh, pts [][3]float64, w, h float64) {
	mlngsAddTaperedSweptBeam(sub, pts, w, h, w, h)
}

func mlngsAddTaperedSweptBeam(sub *mlngsSubmesh, pts [][3]float64, w0, h0, w1, h1 float64) {
	n := len(pts)
	if n < 2 {
		return
	}
	rings := make([][4][3]float64, n)
	for i := 0; i < n; i++ {
		var tan [3]float64
		if i == 0 {
			tan = mlngsSub3(pts[1], pts[0])
		} else if i == n-1 {
			tan = mlngsSub3(pts[n-1], pts[n-2])
		} else {
			tan = mlngsSub3(pts[i+1], pts[i-1])
		}
		tan = mlngsNorm3(tan)
		if mlngsLen3(tan) < 1e-9 {
			tan = [3]float64{0, 1, 0}
		}
		upRef := [3]float64{0, 1, 0}
		if math.Abs(mlngsDot3(tan, upRef)) > 0.92 {
			upRef = [3]float64{1, 0, 0}
		}
		right := mlngsNorm3(mlngsCross3(tan, upRef))
		up := mlngsNorm3(mlngsCross3(right, tan))

		t := float64(i) / float64(n-1)
		hw := (w0 + (w1-w0)*t) * 0.5
		hh := (h0 + (h1-h0)*t) * 0.5
		p := pts[i]
		rings[i][0] = mlngsAdd3(p, mlngsAdd3(mlngsScale3(right, -hw), mlngsScale3(up, -hh)))
		rings[i][1] = mlngsAdd3(p, mlngsAdd3(mlngsScale3(right, hw), mlngsScale3(up, -hh)))
		rings[i][2] = mlngsAdd3(p, mlngsAdd3(mlngsScale3(right, hw), mlngsScale3(up, hh)))
		rings[i][3] = mlngsAdd3(p, mlngsAdd3(mlngsScale3(right, -hw), mlngsScale3(up, hh)))
	}

	for i := 0; i < n-1; i++ {
		for k := 0; k < 4; k++ {
			next := (k + 1) % 4
			sub.addQuadFlat(rings[i][k], rings[i+1][k], rings[i+1][next], rings[i][next])
		}
	}
	// End caps.
	sub.addQuadFlat(rings[0][3], rings[0][2], rings[0][1], rings[0][0])
	sub.addQuadFlat(rings[n-1][0], rings[n-1][1], rings[n-1][2], rings[n-1][3])
}

func mlngsAddCylinderBetween(sub *mlngsSubmesh, a, b [3]float64, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	axis := mlngsSub3(b, a)
	length := mlngsLen3(axis)
	if length < 1e-8 {
		return
	}
	dir := mlngsScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mlngsDot3(dir, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := mlngsNorm3(mlngsCross3(dir, ref))
	v := mlngsNorm3(mlngsCross3(u, dir))

	ringA := make([][3]float64, segs)
	ringB := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mlngsAdd3(mlngsScale3(u, ca), mlngsScale3(v, sa))
		ringA[i] = mlngsAdd3(a, mlngsScale3(radial, r0))
		ringB[i] = mlngsAdd3(b, mlngsScale3(radial, r1))
	}

	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		sub.addQuadFlat(ringA[i], ringB[i], ringB[next], ringA[next])
		sub.addTriFlat(a, ringA[next], ringA[i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		sub.addTriFlat(b, ringB[i], ringB[next], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
	}
}

// -----------------------------------------------------------------------------
// Math, RNG, Color, and Atomic File Helpers
// -----------------------------------------------------------------------------

type mlngsRNG struct {
	state uint64
}

func mlngsNewRNG(seed int64) *mlngsRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlngsRNG{state: s}
}

func (r *mlngsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlngsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mlngsShrinkTowardZero(v, amt float64) float64 {
	if v > amt {
		return v - amt
	}
	if v < -amt {
		return v + amt
	}
	return 0
}

func mlngsAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mlngsSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mlngsScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mlngsDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mlngsCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mlngsLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mlngsDist3(a, b [3]float64) float64 {
	return mlngsLen3(mlngsSub3(a, b))
}

func mlngsNorm3(a [3]float64) [3]float64 {
	l := mlngsLen3(a)
	if l < 1e-12 {
		return [3]float64{0, 0, 0}
	}
	return mlngsScale3(a, 1.0/l)
}

func mlngsRotateEuler(v [3]float64, rx, ry, rz float64) [3]float64 {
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

func mlngsSRGBToLinear(c float64) float64 {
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

func mlngsSRGB3(r, g, b float64) [3]float64 {
	return [3]float64{mlngsSRGBToLinear(r), mlngsSRGBToLinear(g), mlngsSRGBToLinear(b)}
}

func mlngsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mlngsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mlngsCleanZero(v[0]), mlngsCleanZero(v[1]), mlngsCleanZero(v[2])}
}

func mlngsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshlongship-*.tmp")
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
