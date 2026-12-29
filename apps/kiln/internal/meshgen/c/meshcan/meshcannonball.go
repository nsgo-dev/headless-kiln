package meshcan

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
	mcnbDefaultPreset = "pyramid"
	mcnbDefaultFinish = "iron"
	mcnbDefaultScale  = 1.0
	mcnbDefaultLayers = 3
	mcnbDefaultFrame  = true
	mcnbDefaultGlow   = false
	mcnbDefaultSeed   = int64(1)

	mcnbMinLayers = 2
	mcnbMaxLayers = 4
	mcnbBaseRad   = 0.095
)

var MeshcannonballCommand = &clikit.Command{
	Name:    "meshcannonball",
	Summary: "Generate procedural cannonball stacks, shot-garland racks, chain-shot, siege mortar bombs, and heated hot-shot cradles",
	Define:  mcnbDefine,
}

type mcnbOptions struct {
	preset string
	scale  float64
	layers int
	frame  bool
	glow   bool
	finish string
	seed   int64
}

type mcnbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Layers    int        `json:"layers"`
	Frame     bool       `json:"frame"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	ShotCount int        `json:"shotCount"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcnbResult struct {
	clikit.Result
	mcnbReport
}

func mcnbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		layers  int
		frame   bool
		glow    bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mcnbDefaultPreset, "ordnance `style`: pyramid, triangular, chainshot, rack, mortar, or hotshot")
	fs.Float64Var(&scale, "scale", mcnbDefaultScale, "uniform scale `factor` (> 0)")
	fs.IntVar(&layers, "layers", mcnbDefaultLayers, "number of stack `layers` or ordnance count (2..4)")
	fs.BoolVar(&frame, "frame", mcnbDefaultFrame, "include oak shot-garland retaining frame, chocks, or hearth pad")
	fs.BoolVar(&glow, "lit", mcnbDefaultGlow, "enable glowing red-hot heated shot emissive finish")
	fs.StringVar(&finish, "finish", mcnbDefaultFinish, "ordnance surface `finish`: iron, rusted, bronze, or hotshot")
	fs.Int64Var(&seed, "seed", mcnbDefaultSeed, "deterministic PRNG `seed` for cast-iron pitting and placement jitter")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cannonball takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cannonball needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "pyramid", "triangular", "chainshot", "rack", "mortar", "hotshot":
		default:
			return clikit.Usagef("-style must be pyramid, triangular, chainshot, rack, mortar, or hotshot, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if layers < mcnbMinLayers || layers > mcnbMaxLayers {
			return clikit.Usagef("-layers must be in [%d, %d], got %d", mcnbMinLayers, mcnbMaxLayers, layers)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !visited["finish"] && preset == "hotshot" {
			finish = "hotshot"
		}
		switch finish {
		case "iron", "rusted", "bronze", "hotshot":
		default:
			return clikit.Usagef("-finish must be iron, rusted, bronze, or hotshot, got %q", finish)
		}

		effectiveGlow := glow
		if !visited["lit"] && (preset == "hotshot" || finish == "hotshot") {
			effectiveGlow = true
		}

		opts := mcnbOptions{
			preset: preset,
			scale:  scale,
			layers: layers,
			frame:  frame,
			glow:   effectiveGlow,
			finish: finish,
			seed:   seed,
		}

		rep, err := mcnbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcnbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcannonball"},
			mcnbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, layers=%d, shots=%d, frame=%t, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Layers, rep.ShotCount, rep.Frame, rep.Glow, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mcnbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mcnbBuffers struct {
	shot  *mcnbSubmesh
	oak   *mcnbSubmesh
	iron  *mcnbSubmesh
	stone *mcnbSubmesh
	fuse  *mcnbSubmesh
	ember *mcnbSubmesh
}

func mcnbNewBuffers() *mcnbBuffers {
	return &mcnbBuffers{
		shot:  &mcnbSubmesh{},
		oak:   &mcnbSubmesh{},
		iron:  &mcnbSubmesh{},
		stone: &mcnbSubmesh{},
		fuse:  &mcnbSubmesh{},
		ember: &mcnbSubmesh{},
	}
}

func mcnbBuildScene(opts mcnbOptions) (*scenemodel.Built, mcnbReport, error) {
	if math.IsNaN(opts.scale) || math.IsInf(opts.scale, 0) || opts.scale <= 0 {
		return nil, mcnbReport{}, fmt.Errorf("gen mesh cannonball: invalid scale %v", opts.scale)
	}
	if opts.layers < mcnbMinLayers || opts.layers > mcnbMaxLayers {
		return nil, mcnbReport{}, fmt.Errorf("gen mesh cannonball: layers must be in [%d, %d], got %d", mcnbMinLayers, mcnbMaxLayers, opts.layers)
	}

	buf := mcnbNewBuffers()
	rng := mcnbNewRNG(opts.seed)
	r := mcnbBaseRad * opts.scale
	shotCount := 0

	switch opts.preset {
	case "pyramid":
		shotCount = mcnbBuildPyramid(buf, rng, r, opts)
	case "triangular":
		shotCount = mcnbBuildTriangular(buf, rng, r, opts)
	case "chainshot":
		shotCount = mcnbBuildChainshot(buf, rng, r, opts)
	case "rack":
		shotCount = mcnbBuildRack(buf, rng, r, opts)
	case "mortar":
		shotCount = mcnbBuildMortar(buf, rng, r, opts)
	case "hotshot":
		shotCount = mcnbBuildHotshot(buf, rng, r, opts)
	default:
		return nil, mcnbReport{}, fmt.Errorf("gen mesh cannonball: unsupported style %q", opts.preset)
	}

	allSubs := []*mcnbSubmesh{buf.shot, buf.oak, buf.iron, buf.stone, buf.fuse, buf.ember}
	mcnbGroundAll(allSubs)

	shotColor, shotRough, shotMetal, shotEmissive := mcnbShotMaterial(opts.finish, opts.glow)

	type mcnbMatSpec struct {
		name     string
		sub      *mcnbSubmesh
		color    math3d.Vec4
		rough    float32
		metal    float32
		emissive math3d.Vec3
	}

	specs := []mcnbMatSpec{
		{
			name:     "cannonball_shot",
			sub:      buf.shot,
			color:    shotColor,
			rough:    shotRough,
			metal:    shotMetal,
			emissive: shotEmissive,
		},
		{
			name:  "shot_garland_oak",
			sub:   buf.oak,
			color: mcnbHexVec4(0x5c, 0x43, 0x2c),
			rough: 0.78,
			metal: 0.02,
		},
		{
			name:  "forged_iron",
			sub:   buf.iron,
			color: mcnbHexVec4(0x28, 0x2a, 0x2e),
			rough: 0.52,
			metal: 0.90,
		},
		{
			name:  "stone_bastion",
			sub:   buf.stone,
			color: mcnbHexVec4(0x6d, 0x6a, 0x62),
			rough: 0.88,
			metal: 0.0,
		},
		{
			name:  "mortar_fuse_wood",
			sub:   buf.fuse,
			color: mcnbHexVec4(0x9e, 0x7c, 0x52),
			rough: 0.74,
			metal: 0.0,
		},
		{
			name:     "heated_ember",
			sub:      buf.ember,
			color:    mcnbHexVec4(0x3a, 0x12, 0x08),
			rough:    0.85,
			metal:    0.0,
			emissive: math3d.Vec3{X: 2.6, Y: 0.55, Z: 0.08},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name:        sp.name,
				DoubleSided: sp.name == "shot_garland_oak", // seen from both sides
				BaseColor:   sp.color,
				Roughness:   sp.rough,
				Metallic:    sp.metal,
				Emissive:    sp.emissive,
			},
		})
		matNames = append(matNames, sp.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cannonball_" + opts.preset)
	if err := root.AddChild(node); err != nil {
		return nil, mcnbReport{}, fmt.Errorf("gen mesh cannonball: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cannonball_" + opts.preset: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cannonball_" + opts.preset,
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

	rep := mcnbReport{
		Preset:    opts.preset,
		Finish:    opts.finish,
		Scale:     opts.scale,
		Layers:    opts.layers,
		Frame:     opts.frame,
		Glow:      opts.glow,
		Seed:      opts.seed,
		ShotCount: shotCount,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcnbCleanVec3(bMin),
		BoundsMax: mcnbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcnbWriteGLB(outPath string, opts mcnbOptions) (mcnbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcnbReport{}, errors.New("gen mesh cannonball: output path is required")
	}

	built, rep, err := mcnbBuildScene(opts)
	if err != nil {
		return mcnbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcnbReport{}, fmt.Errorf("gen mesh cannonball: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcnbReport{}, fmt.Errorf("gen mesh cannonball: mkdir: %w", err)
	}
	if err := mcnbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcnbReport{}, fmt.Errorf("gen mesh cannonball: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcnbShotMaterial(finish string, glow bool) (math3d.Vec4, float32, float32, math3d.Vec3) {
	var col math3d.Vec4
	var rough, metal float32
	var em math3d.Vec3

	switch finish {
	case "rusted":
		col = mcnbHexVec4(0x5c, 0x3a, 0x28)
		rough = 0.82
		metal = 0.45
	case "bronze":
		col = mcnbHexVec4(0x7d, 0x63, 0x38)
		rough = 0.44
		metal = 0.88
	case "hotshot":
		col = mcnbHexVec4(0x5e, 0x1a, 0x0c)
		rough = 0.55
		metal = 0.65
	default: // iron
		col = mcnbHexVec4(0x33, 0x36, 0x3b)
		rough = 0.62
		metal = 0.85
	}

	if glow {
		if finish == "hotshot" {
			em = math3d.Vec3{X: 2.4, Y: 0.48, Z: 0.08}
		} else {
			em = math3d.Vec3{X: 1.8, Y: 0.35, Z: 0.05}
		}
	}
	return col, rough, metal, em
}

// mcnbBuildPyramid creates a classic square-base N-layer pyramidal cannonball stack
// held inside a mortised heavy-oak timber shot-garland curb frame.
func mcnbBuildPyramid(buf *mcnbBuffers, rng *mcnbRNG, r float64, opts mcnbOptions) int {
	d := 2.0 * r
	dy := r * math.Sqrt2
	count := 0

	for layer := 0; layer < opts.layers; layer++ {
		n := opts.layers - layer
		y := r + float64(layer)*dy
		half := float64(n-1) * 0.5
		for ix := 0; ix < n; ix++ {
			for iz := 0; iz < n; iz++ {
				jx := (rng.float64() - 0.5) * 0.004 * r
				jz := (rng.float64() - 0.5) * 0.004 * r
				cx := (float64(ix)-half)*d + jx
				cz := (float64(iz)-half)*d + jz
				mcnbAddSphere(buf.shot, [3]float64{cx, y, cz}, r, 14, 20, 0.012, rng)
				count++
			}
		}
	}

	if opts.frame {
		innerHalf := float64(opts.layers)*r + 0.08*r
		beamW := 0.85 * r
		beamH := 0.90 * r
		outerLen := 2.0*innerHalf + 2.0*beamW + 0.30*r
		railOff := innerHalf + beamW*0.5

		// Four mortised heavy-oak timber curb beams with slight tenon overhangs.
		mcnbAddBox(buf.oak, [3]float64{0, beamH * 0.5, railOff}, [3]float64{outerLen, beamH, beamW}, 0)
		mcnbAddBox(buf.oak, [3]float64{0, beamH * 0.5, -railOff}, [3]float64{outerLen, beamH, beamW}, 0)
		mcnbAddBox(buf.oak, [3]float64{railOff, beamH * 0.5, 0}, [3]float64{beamW, beamH, outerLen}, 0)
		mcnbAddBox(buf.oak, [3]float64{-railOff, beamH * 0.5, 0}, [3]float64{beamW, beamH, outerLen}, 0)

		// Chamfered inner oak retaining ledges.
		ledgeW := 0.28 * r
		ledgeH := 0.35 * r
		mcnbAddBox(buf.oak, [3]float64{0, ledgeH * 0.5, innerHalf - ledgeW*0.3}, [3]float64{2.0 * innerHalf, ledgeH, ledgeW}, 0)
		mcnbAddBox(buf.oak, [3]float64{0, ledgeH * 0.5, -(innerHalf - ledgeW*0.3)}, [3]float64{2.0 * innerHalf, ledgeH, ledgeW}, 0)
		mcnbAddBox(buf.oak, [3]float64{innerHalf - ledgeW*0.3, ledgeH * 0.5, 0}, [3]float64{ledgeW, ledgeH, 2.0 * innerHalf}, 0)
		mcnbAddBox(buf.oak, [3]float64{-(innerHalf - ledgeW*0.3), ledgeH * 0.5, 0}, [3]float64{ledgeW, ledgeH, 2.0 * innerHalf}, 0)

		// Forged iron corner L-straps and dome-head bolts.
		strapT := 0.08 * r
		strapLen := 1.45 * beamW
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				cx := sx * railOff
				cz := sz * railOff
				mcnbAddBox(buf.iron, [3]float64{cx, beamH + strapT*0.5, cz}, [3]float64{beamW * 1.05, strapT, beamW * 1.05}, 0)
				mcnbAddBox(buf.iron, [3]float64{cx - sx*strapLen*0.35, beamH + strapT*0.45, cz}, [3]float64{strapLen * 0.7, strapT * 0.9, beamW * 0.45}, 0)
				mcnbAddBox(buf.iron, [3]float64{cx, beamH + strapT*0.45, cz - sz*strapLen*0.35}, [3]float64{beamW * 0.45, strapT * 0.9, strapLen * 0.7}, 0)
				mcnbAddCylinder(buf.iron,
					[3]float64{cx, beamH + strapT, cz},
					[3]float64{cx, beamH + strapT + 0.14*r, cz},
					0.14*r, 0.11*r, 8, false, true)
			}
		}
	}

	return count
}

// mcnbBuildTriangular creates a tetrahedral 3-sided cannonball pyramid stack on stone bastion paving.
func mcnbBuildTriangular(buf *mcnbBuffers, rng *mcnbRNG, r float64, opts mcnbOptions) int {
	d := 2.0 * r
	sqrt3 := math.Sqrt(3.0)
	dy := r * math.Sqrt(8.0/3.0)
	slabH := 0.65 * r
	count := 0

	// Dressed hexagonal stone bastion paving slab beneath the stack.
	baseSpan := float64(opts.layers) * d
	slabR := baseSpan*0.88 + 0.9*r
	mcnbAddPrism(buf.stone, [3]float64{0, slabH * 0.5, 0}, slabR, slabH, 6, math.Pi/6.0)
	// Upper chamfered stone plinth cap.
	mcnbAddPrism(buf.stone, [3]float64{0, slabH + 0.08*r, 0}, slabR*0.92, 0.16*r, 6, math.Pi/6.0)

	topSlabY := slabH + 0.16*r

	for layer := 0; layer < opts.layers; layer++ {
		n := opts.layers - layer
		y := topSlabY + r + float64(layer)*dy
		for row := 0; row < n; row++ {
			cols := n - row
			for col := 0; col < cols; col++ {
				jx := (rng.float64() - 0.5) * 0.004 * r
				jz := (rng.float64() - 0.5) * 0.004 * r
				cx := (float64(col)+0.5*float64(row)-float64(n-1)*0.5)*d + jx
				cz := (float64(row)*sqrt3*0.5-float64(n-1)*sqrt3/6.0)*d + jz
				mcnbAddSphere(buf.shot, [3]float64{cx, y, cz}, r, 14, 20, 0.012, rng)
				count++
			}
		}
	}

	if opts.frame {
		// Triangular mortised oak retaining curb with iron corner straps bolted to the bastion paving.
		n := float64(opts.layers)
		curbH := 0.72 * r
		curbW := 0.68 * r
		// Three vertices of an equilateral triangle enclosing the bottom layer.
		triR := (n-1)*d/sqrt3 + 2.35*r
		var verts [3][3]float64
		for i := 0; i < 3; i++ {
			ang := -math.Pi/2.0 + float64(i)*2.0*math.Pi/3.0
			verts[i] = [3]float64{triR * math.Cos(ang), topSlabY + curbH*0.5, triR * math.Sin(ang)}
		}
		for i := 0; i < 3; i++ {
			p0 := verts[i]
			p1 := verts[(i+1)%3]
			mcnbAddOrientedBox(buf.oak, p0, p1, curbW, curbH)
			// Iron corner bolt and bracket at each vertex.
			mcnbAddCylinder(buf.iron,
				[3]float64{p0[0], topSlabY, p0[2]},
				[3]float64{p0[0], topSlabY + curbH + 0.12*r, p0[2]},
				0.26*r, 0.22*r, 8, false, true)
		}
	}

	return count
}

// mcnbBuildChainshot creates naval rigging-destroying twin iron half-spheres linked by
// forged iron chain resting beside a coopered oak powder keg and spare bar-shot.
func mcnbBuildChainshot(buf *mcnbBuffers, rng *mcnbRNG, r float64, opts mcnbOptions) int {
	shotR := 1.15 * r
	deckH := 0.0
	if opts.frame {
		deckH = 0.42 * r
		// Weathered oak gun-deck planks beneath the ordnance.
		plankW := 1.65 * r
		for i := -2; i <= 2; i++ {
			pz := float64(i) * (plankW + 0.06*r)
			mcnbAddBox(buf.oak, [3]float64{0, deckH * 0.5, pz}, [3]float64{10.5 * r, deckH, plankW}, 0)
		}
		// Transverse oak sleeper rails underneath.
		mcnbAddBox(buf.oak, [3]float64{-3.6 * r, deckH * 0.2, 0}, [3]float64{0.7 * r, deckH * 0.4, 8.2 * r}, 0)
		mcnbAddBox(buf.oak, [3]float64{3.6 * r, deckH * 0.2, 0}, [3]float64{0.7 * r, deckH * 0.4, 8.2 * r}, 0)
	}

	// Twin iron half-spheres (chain-shot) placed in the foreground.
	leftCenter := [3]float64{-2.55 * r, deckH + shotR, 1.35 * r}
	rightCenter := [3]float64{0.95 * r, deckH + shotR, 1.85 * r}

	mcnbAddHemisphere(buf.shot, leftCenter, shotR, [3]float64{-0.96, 0.22, -0.16}, 12, 20)
	mcnbAddHemisphere(buf.shot, rightCenter, shotR, [3]float64{0.95, 0.25, 0.18}, 12, 20)

	// Forged iron eye-lugs embedded into the flat cut faces of each half-sphere.
	leftEye := [3]float64{leftCenter[0] + 0.24*shotR, leftCenter[1] - 0.06*shotR, leftCenter[2] + 0.04*shotR}
	rightEye := [3]float64{rightCenter[0] - 0.24*shotR, rightCenter[1] - 0.06*shotR, rightCenter[2] - 0.04*shotR}
	mcnbAddTorus(buf.iron, leftEye, [3]float64{0, 0, 1}, 0.24*shotR, 0.07*shotR, 12, 8)
	mcnbAddTorus(buf.iron, rightEye, [3]float64{0, 0, 1}, 0.24*shotR, 0.07*shotR, 12, 8)

	// Draped forged iron chain of alternating interlocking torus links between the two eyes.
	links := 7 + opts.layers
	for i := 0; i < links; i++ {
		t := (float64(i) + 0.5) / float64(links)
		sag := 4.0 * t * (1.0 - t) * 0.72 * shotR
		lx := leftEye[0] + (rightEye[0]-leftEye[0])*t
		ly := leftEye[1] + (rightEye[1]-leftEye[1])*t - sag
		if ly < deckH+0.18*shotR {
			ly = deckH + 0.18*shotR
		}
		lz := leftEye[2] + (rightEye[2]-leftEye[2])*t + math.Sin(t*math.Pi)*0.32*shotR
		var normal [3]float64
		if i%2 == 0 {
			normal = [3]float64{0, 1, 0}
		} else {
			normal = [3]float64{0, 0, 1}
		}
		mcnbAddTorus(buf.iron, [3]float64{lx, ly, lz}, normal, 0.22*shotR, 0.065*shotR, 12, 8)
	}

	// Coopered oak powder keg resting behind-right of the chain-shot.
	kegH := 4.6 * r
	kegR := 1.55 * r
	kegCenter := [3]float64{2.35 * r, deckH + kegH*0.5, -1.65 * r}
	mcnbAddBarrel(buf.oak, kegCenter, kegR, 0.24*r, kegH, 18)

	// Four forged iron barrel hoops around the oak powder keg.
	for _, frac := range []float64{-0.40, -0.18, 0.18, 0.40} {
		hy := kegCenter[1] + frac*kegH
		bulgeScale := 1.0 - 4.0*frac*frac
		hr := kegR + 0.24*r*bulgeScale + 0.03*r
		mcnbAddTorus(buf.iron, [3]float64{kegCenter[0], hy, kegCenter[2]}, [3]float64{0, 1, 0}, hr, 0.06*r, 20, 8)
	}
	// Turned wooden bung plug on the powder keg top head.
	mcnbAddCylinder(buf.fuse,
		[3]float64{kegCenter[0] + 0.35*r, deckH + kegH - 0.15*r, kegCenter[2] + 0.25*r},
		[3]float64{kegCenter[0] + 0.35*r, deckH + kegH + 0.18*r, kegCenter[2] + 0.25*r},
		0.18*r, 0.22*r, 10, false, true)

	// Spare bar-shot resting to the left-rear (twin iron half-spheres joined by forged iron bar).
	barY := deckH + shotR*0.92
	barP0 := [3]float64{-3.15 * r, barY, -1.95 * r}
	barP1 := [3]float64{-0.85 * r, barY, -1.10 * r}
	dir := mcnbNormalize3([3]float64{barP1[0] - barP0[0], barP1[1] - barP0[1], barP1[2] - barP0[2]})
	mcnbAddHemisphere(buf.shot, barP0, shotR*0.92, [3]float64{-dir[0], -dir[1], -dir[2]}, 12, 18)
	mcnbAddHemisphere(buf.shot, barP1, shotR*0.92, dir, 12, 18)
	mcnbAddOrientedBox(buf.iron, barP0, barP1, 0.28*r, 0.28*r)

	// Extra loose round cannonballs depending on layers.
	shotCount := 4
	for i := 0; i < opts.layers-2; i++ {
		bx := (-1.4 + float64(i)*2.1) * r
		bz := -2.55 * r
		mcnbAddSphere(buf.shot, [3]float64{bx, deckH + r, bz}, r, 12, 18, 0.012, rng)
		shotCount++
	}

	return shotCount
}

// mcnbBuildRack creates a ship's gun-deck long timber shot-garland rail with recessed
// circular sockets holding a neat row of iron cannonballs and a resting wooden rammer/sponge.
func mcnbBuildRack(buf *mcnbBuffers, rng *mcnbRNG, r float64, opts mcnbOptions) int {
	ballCount := opts.layers + 3 // 5..7 balls
	spacing := 2.35 * r
	railLen := float64(ballCount)*spacing + 1.2*r
	railW := 2.65 * r
	railH := 0.82 * r

	// Main heavy-oak shot-garland timber beam.
	mcnbAddBox(buf.oak, [3]float64{0, railH * 0.5, 0}, [3]float64{railLen, railH, railW}, 0)

	// Recessed circular socket rims and seated cannonballs along the rail.
	halfSpan := float64(ballCount-1) * 0.5 * spacing
	for i := 0; i < ballCount; i++ {
		cx := -halfSpan + float64(i)*spacing
		// Carved socket rim collar on top of the timber rail.
		mcnbAddTorus(buf.oak, [3]float64{cx, railH + 0.04*r, 0}, [3]float64{0, 1, 0}, 0.88*r, 0.14*r, 16, 8)
		// Cannonball seated cleanly inside the socket recess.
		jx := (rng.float64() - 0.5) * 0.005 * r
		mcnbAddSphere(buf.shot, [3]float64{cx + jx, railH + 0.72*r, 0}, r, 14, 20, 0.012, rng)
	}

	// Forged iron deck-mounting bolts and end straps.
	for _, sx := range []float64{-1, 1} {
		ex := sx * (railLen*0.5 - 0.35*r)
		mcnbAddBox(buf.iron, [3]float64{ex, railH + 0.04*r, 0}, [3]float64{0.32 * r, 0.08 * r, railW * 1.02}, 0)
		for _, sz := range []float64{-0.85 * r, 0.85 * r} {
			mcnbAddCylinder(buf.iron,
				[3]float64{ex, railH + 0.06*r, sz},
				[3]float64{ex, railH + 0.22*r, sz},
				0.13*r, 0.11*r, 8, false, true)
		}
	}

	if opts.frame {
		// Twin oak end-chocks and side retaining lips anchoring the shot-garland rail.
		for _, sx := range []float64{-1, 1} {
			mcnbAddBox(buf.oak, [3]float64{sx * (railLen*0.5 + 0.25*r), railH * 0.45, 0}, [3]float64{0.5 * r, railH * 0.9, railW * 1.18}, 0)
		}
		for _, sz := range []float64{-1, 1} {
			mcnbAddBox(buf.oak, [3]float64{0, railH * 0.22, sz * (railW*0.5 + 0.20*r)}, [3]float64{railLen, railH * 0.44, 0.40 * r}, 0)
		}
	}

	// Wooden cannon rammer / sponge staff resting on twin oak saddle cradles behind the rail.
	staffZ := -railW*0.5 - 1.45*r
	staffY := 0.85 * r
	staffHalf := railLen * 0.56
	for _, sx := range []float64{-0.32 * railLen, 0.32 * railLen} {
		mcnbAddBox(buf.oak, [3]float64{sx, staffY * 0.42, staffZ}, [3]float64{0.55 * r, staffY * 0.84, 1.1 * r}, 0)
	}
	// Long turned oak shaft.
	mcnbAddCylinder(buf.oak,
		[3]float64{-staffHalf, staffY, staffZ},
		[3]float64{staffHalf, staffY, staffZ},
		0.22*r, 0.22*r, 12, true, true)
	// Tapered wooden rammer head on the -X end + iron ferrule band.
	mcnbAddCylinder(buf.oak,
		[3]float64{-staffHalf - 1.15*r, staffY, staffZ},
		[3]float64{-staffHalf + 0.15*r, staffY, staffZ},
		0.72*r, 0.58*r, 16, true, true)
	mcnbAddTorus(buf.iron, [3]float64{-staffHalf + 0.12*r, staffY, staffZ}, [3]float64{1, 0, 0}, 0.30*r, 0.06*r, 12, 8)
	// Sheepskin / wooden sponge cylinder head on the +X end + iron ferrule band.
	mcnbAddCylinder(buf.fuse,
		[3]float64{staffHalf - 0.10*r, staffY, staffZ},
		[3]float64{staffHalf + 1.35*r, staffY, staffZ},
		0.76*r, 0.72*r, 16, true, true)
	mcnbAddTorus(buf.iron, [3]float64{staffHalf - 0.10*r, staffY, staffZ}, [3]float64{1, 0, 0}, 0.30*r, 0.06*r, 12, 8)

	return ballCount
}

// mcnbBuildMortar creates heavy hollow iron siege mortar bomb spheres with
// projecting wooden fuse plugs and side forged-iron lifting lugs.
func mcnbBuildMortar(buf *mcnbBuffers, rng *mcnbRNG, r float64, opts mcnbOptions) int {
	bombR := 1.42 * r
	baseY := 0.0

	if opts.frame {
		// Notched oak mortar-bed transport skid frame with iron corner bolts.
		skidH := 0.55 * r
		skidW := 5.6 * r
		skidD := 4.8 * r
		mcnbAddBox(buf.oak, [3]float64{0, skidH * 0.5, -skidD * 0.36}, [3]float64{skidW, skidH, 0.95 * r}, 0)
		mcnbAddBox(buf.oak, [3]float64{0, skidH * 0.5, skidD * 0.36}, [3]float64{skidW, skidH, 0.95 * r}, 0)
		mcnbAddBox(buf.oak, [3]float64{-skidW * 0.42, skidH * 0.35, 0}, [3]float64{0.75 * r, skidH * 0.7, skidD}, 0)
		mcnbAddBox(buf.oak, [3]float64{skidW * 0.42, skidH * 0.35, 0}, [3]float64{0.75 * r, skidH * 0.7, skidD}, 0)
		for _, sx := range []float64{-skidW * 0.42, skidW * 0.42} {
			for _, sz := range []float64{-skidD * 0.36, skidD * 0.36} {
				mcnbAddCylinder(buf.iron,
					[3]float64{sx, skidH, sz},
					[3]float64{sx, skidH + 0.14*r, sz},
					0.14*r, 0.11*r, 8, false, true)
			}
		}
		baseY = skidH * 0.75
	}

	// Place opts.layers (2..4) siege mortar bombs in a compact battery cluster.
	type bombPlacement struct {
		x, z float64
		tilt float64
		yaw  float64
		rad  float64
	}
	placements := []bombPlacement{
		{x: 0, z: -0.95 * bombR, tilt: 0.10, yaw: 0.25, rad: bombR * 1.08},
		{x: -1.18 * bombR, z: 0.85 * bombR, tilt: 0.18, yaw: -0.60, rad: bombR * 0.96},
		{x: 1.18 * bombR, z: 0.85 * bombR, tilt: 0.14, yaw: 0.90, rad: bombR * 0.96},
		{x: 0, z: 0.25 * bombR, tilt: 0.06, yaw: 1.40, rad: bombR * 0.92},
	}

	count := opts.layers
	for i := 0; i < count; i++ {
		pl := placements[i]
		by := baseY + pl.rad
		if i == 3 {
			// Fourth bomb stacked atop the 3-bomb triangle.
			by = baseY + pl.rad + bombR*1.58
		}
		center := [3]float64{pl.x, by, pl.z}
		mcnbAddSphere(buf.shot, center, pl.rad, 16, 22, 0.014, rng)

		// Fuse axis tilted slightly from vertical for natural silhouette.
		axis := mcnbNormalize3([3]float64{
			math.Sin(pl.tilt) * math.Cos(pl.yaw),
			math.Cos(pl.tilt),
			math.Sin(pl.tilt) * math.Sin(pl.yaw),
		})
		// Recessed iron fuse-hole collar ring.
		collarPos := [3]float64{
			center[0] + axis[0]*pl.rad*0.97,
			center[1] + axis[1]*pl.rad*0.97,
			center[2] + axis[2]*pl.rad*0.97,
		}
		mcnbAddTorus(buf.iron, collarPos, axis, 0.24*pl.rad, 0.055*pl.rad, 14, 8)

		// Projecting tapered wooden fuse plug.
		fuseStart := [3]float64{
			center[0] + axis[0]*pl.rad*0.88,
			center[1] + axis[1]*pl.rad*0.88,
			center[2] + axis[2]*pl.rad*0.88,
		}
		fuseEnd := [3]float64{
			center[0] + axis[0]*pl.rad*1.42,
			center[1] + axis[1]*pl.rad*1.42,
			center[2] + axis[2]*pl.rad*1.42,
		}
		mcnbAddCylinder(buf.fuse, fuseStart, fuseEnd, 0.19*pl.rad, 0.13*pl.rad, 12, false, true)

		if opts.glow {
			// Lit smoldering fuse ember tip.
			emberEnd := [3]float64{
				fuseEnd[0] + axis[0]*0.12*pl.rad,
				fuseEnd[1] + axis[1]*0.12*pl.rad,
				fuseEnd[2] + axis[2]*0.12*pl.rad,
			}
			mcnbAddSphere(buf.ember, emberEnd, 0.11*pl.rad, 8, 12, 0.0, rng)
		}

		// Twin forged iron side lifting lugs flanking the fuse hole.
		side := mcnbNormalize3(mcnbCross(axis, [3]float64{0, 0, 1}))
		if mcnbLen3(side) < 1e-4 {
			side = [3]float64{1, 0, 0}
		}
		fwd := mcnbNormalize3(mcnbCross(side, axis))
		for _, s := range []float64{-1, 1} {
			lugDir := mcnbNormalize3([3]float64{
				axis[0]*0.74 + side[0]*s*0.67,
				axis[1]*0.74 + side[1]*s*0.67,
				axis[2]*0.74 + side[2]*s*0.67,
			})
			lugCenter := [3]float64{
				center[0] + lugDir[0]*pl.rad*1.03,
				center[1] + lugDir[1]*pl.rad*1.03,
				center[2] + lugDir[2]*pl.rad*1.03,
			}
			mcnbAddTorus(buf.iron, lugCenter, fwd, 0.18*pl.rad, 0.05*pl.rad, 12, 8)
		}
	}

	return count
}

// mcnbBuildHotshot creates a forged iron carrying cradle holding glowing red-hot
// heated cannonballs over furnace embers, resting beside forged iron hot-shot tongs.
func mcnbBuildHotshot(buf *mcnbBuffers, rng *mcnbRNG, r float64, opts mcnbOptions) int {
	baseY := 0.0
	if opts.frame {
		// Low coastal-fortress stone hearth pad beneath the hot-shot furnace cradle.
		padH := 0.45 * r
		mcnbAddPrism(buf.stone, [3]float64{0, padH * 0.5, 0}, 5.4*r, padH, 8, math.Pi/8.0)
		baseY = padH
	}

	shotCount := opts.layers
	spacing := 2.30 * r
	cradleLen := float64(shotCount)*spacing + 1.0*r
	cradleW := 2.25 * r
	footH := 1.15 * r
	railY := baseY + footH + 0.55*r

	// Four splayed forged iron cradle legs grounded on baseY.
	legX := cradleLen * 0.42
	legZ := cradleW * 0.48
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pTop := [3]float64{sx * legX, railY, sz * legZ}
			pBot := [3]float64{sx * (legX + 0.35*r), baseY, sz * (legZ + 0.35*r)}
			mcnbAddCylinder(buf.iron, pBot, pTop, 0.14*r, 0.16*r, 8, true, true)
		}
	}

	// Twin long forged iron carrying handle poles extending past both ends.
	handleHalf := cradleLen*0.5 + 2.4*r
	for _, sz := range []float64{-legZ, legZ} {
		mcnbAddCylinder(buf.iron,
			[3]float64{-handleHalf, railY, sz},
			[3]float64{handleHalf, railY, sz},
			0.16*r, 0.16*r, 10, true, true)
		// Flared end grip knobs on the iron carrying poles.
		for _, sx := range []float64{-1, 1} {
			mcnbAddSphere(buf.iron, [3]float64{sx * handleHalf, railY, sz}, 0.23*r, 8, 10, 0, rng)
		}
	}

	// Lower forged iron grate pan and transverse cradle bars.
	grateY := baseY + footH*0.62
	mcnbAddBox(buf.iron, [3]float64{0, grateY, 0}, [3]float64{cradleLen * 0.92, 0.14 * r, cradleW * 0.85}, 0)
	barCount := shotCount + 2
	for i := 0; i < barCount; i++ {
		t := float64(i)/float64(barCount-1) - 0.5
		bx := t * cradleLen * 0.88
		mcnbAddOrientedBox(buf.iron,
			[3]float64{bx, railY, -legZ},
			[3]float64{bx, grateY, -legZ * 0.72},
			0.14*r, 0.14*r)
		mcnbAddOrientedBox(buf.iron,
			[3]float64{bx, railY, legZ},
			[3]float64{bx, grateY, legZ * 0.72},
			0.14*r, 0.14*r)
	}

	// Glowing furnace ember bed seated on the lower iron grate.
	for i := 0; i < shotCount*4; i++ {
		ex := (rng.float64() - 0.5) * cradleLen * 0.78
		ez := (rng.float64() - 0.5) * cradleW * 0.60
		er := (0.24 + rng.float64()*0.18) * r
		mcnbAddSphere(buf.ember, [3]float64{ex, grateY + er*0.65, ez}, er, 8, 10, 0.15, rng)
	}

	// Circular forged iron shot-retaining rings holding the glowing red-hot cannonballs.
	halfSpan := float64(shotCount-1) * 0.5 * spacing
	for i := 0; i < shotCount; i++ {
		cx := -halfSpan + float64(i)*spacing
		mcnbAddTorus(buf.iron, [3]float64{cx, railY, 0}, [3]float64{0, 1, 0}, 0.92*r, 0.12*r, 16, 8)
		mcnbAddSphere(buf.shot, [3]float64{cx, railY + 0.55*r, 0}, r, 14, 20, 0.012, rng)
	}

	// Forged iron hot-shot tongs resting beside the cradle on the front side.
	tongsY := baseY + 0.16*r
	tongsZ := legZ + 1.55*r
	pivot := [3]float64{0.65 * r, tongsY, tongsZ}
	// Twin long scissor handles extending toward -X.
	mcnbAddOrientedBox(buf.iron, pivot, [3]float64{-3.8 * r, tongsY, tongsZ - 0.55*r}, 0.14*r, 0.12*r)
	mcnbAddOrientedBox(buf.iron, pivot, [3]float64{-3.8 * r, tongsY, tongsZ + 0.55*r}, 0.14*r, 0.12*r)
	// Curved grasping jaws extending toward +X.
	jawMidL := [3]float64{1.75 * r, tongsY, tongsZ - 0.85*r}
	jawMidR := [3]float64{1.75 * r, tongsY, tongsZ + 0.85*r}
	jawTipL := [3]float64{2.75 * r, tongsY, tongsZ - 0.35*r}
	jawTipR := [3]float64{2.75 * r, tongsY, tongsZ + 0.35*r}
	mcnbAddOrientedBox(buf.iron, pivot, jawMidL, 0.14*r, 0.14*r)
	mcnbAddOrientedBox(buf.iron, jawMidL, jawTipL, 0.14*r, 0.18*r)
	mcnbAddOrientedBox(buf.iron, pivot, jawMidR, 0.14*r, 0.14*r)
	mcnbAddOrientedBox(buf.iron, jawMidR, jawTipR, 0.14*r, 0.18*r)
	// Riveted pivot pin.
	mcnbAddCylinder(buf.iron,
		[3]float64{pivot[0], tongsY - 0.12*r, pivot[2]},
		[3]float64{pivot[0], tongsY + 0.16*r, pivot[2]},
		0.14*r, 0.14*r, 8, true, true)

	return shotCount
}

// --- Geometry primitives ---

func mcnbGroundAll(subs []*mcnbSubmesh) {
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

func (s *mcnbSubmesh) addTri(p0, p1, p2 [3]float64, n0, n1, n2 [3]float64, uv0, uv1, uv2 [2]float64) {
	base := uint32(len(s.positions))
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	s.normals = append(s.normals,
		math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
		math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
		math3d.Vec3{X: float32(n2[0]), Y: float32(n2[1]), Z: float32(n2[2])},
	)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mcnbSubmesh) addQuad(p0, p1, p2, p3 [3]float64, n [3]float64) {
	base := uint32(len(s.positions))
	nf := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	s.normals = append(s.normals, nf, nf, nf, nf)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func mcnbAddBox(sub *mcnbSubmesh, center, size [3]float64, rotY float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	c, sn := math.Cos(rotY), math.Sin(rotY)
	xform := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			center[0] + lx*c + lz*sn,
			center[1] + ly,
			center[2] - lx*sn + lz*c,
		}
	}
	rotN := func(nx, ny, nz float64) [3]float64 {
		return [3]float64{nx*c + nz*sn, ny, -nx*sn + nz*c}
	}

	// +Y top
	sub.addQuad(xform(-hx, hy, hz), xform(hx, hy, hz), xform(hx, hy, -hz), xform(-hx, hy, -hz), rotN(0, 1, 0))
	// -Y bottom
	sub.addQuad(xform(-hx, -hy, -hz), xform(hx, -hy, -hz), xform(hx, -hy, hz), xform(-hx, -hy, hz), rotN(0, -1, 0))
	// +Z front
	sub.addQuad(xform(-hx, -hy, hz), xform(hx, -hy, hz), xform(hx, hy, hz), xform(-hx, hy, hz), rotN(0, 0, 1))
	// -Z back
	sub.addQuad(xform(hx, -hy, -hz), xform(-hx, -hy, -hz), xform(-hx, hy, -hz), xform(hx, hy, -hz), rotN(0, 0, -1))
	// +X right
	sub.addQuad(xform(hx, -hy, hz), xform(hx, -hy, -hz), xform(hx, hy, -hz), xform(hx, hy, hz), rotN(1, 0, 0))
	// -X left
	sub.addQuad(xform(-hx, -hy, -hz), xform(-hx, -hy, hz), xform(-hx, hy, hz), xform(-hx, hy, -hz), rotN(-1, 0, 0))
}

func mcnbAddOrientedBox(sub *mcnbSubmesh, p0, p1 [3]float64, width, height float64) {
	diff := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	length := mcnbLen3(diff)
	if length < 1e-9 {
		return
	}
	axis := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	up := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.95 {
		up = [3]float64{1, 0, 0}
	}
	side := mcnbNormalize3(mcnbCross(axis, up))
	u := mcnbNormalize3(mcnbCross(side, axis))

	hw, hh := width*0.5, height*0.5
	pt := func(base [3]float64, sw, sh float64) [3]float64 {
		return [3]float64{
			base[0] + side[0]*sw + u[0]*sh,
			base[1] + side[1]*sw + u[1]*sh,
			base[2] + side[2]*sw + u[2]*sh,
		}
	}

	a00 := pt(p0, -hw, -hh)
	a10 := pt(p0, hw, -hh)
	a11 := pt(p0, hw, hh)
	a01 := pt(p0, -hw, hh)

	b00 := pt(p1, -hw, -hh)
	b10 := pt(p1, hw, -hh)
	b11 := pt(p1, hw, hh)
	b01 := pt(p1, -hw, hh)

	negAxis := [3]float64{-axis[0], -axis[1], -axis[2]}
	negSide := [3]float64{-side[0], -side[1], -side[2]}
	negU := [3]float64{-u[0], -u[1], -u[2]}

	sub.addQuad(a01, a11, b11, b01, u)
	sub.addQuad(b00, b10, a10, a00, negU)
	sub.addQuad(a10, b10, b11, a11, side)
	sub.addQuad(b00, a00, a01, b01, negSide)
	sub.addQuad(a00, a10, a11, a01, negAxis)
	sub.addQuad(b10, b00, b01, b11, axis)
}

func mcnbAddSphere(sub *mcnbSubmesh, center [3]float64, radius float64, latSegs, lonSegs int, jitter float64, rng *mcnbRNG) {
	phaseA := 0.0
	phaseB := 0.0
	if rng != nil {
		phaseA = rng.float64() * 2.0 * math.Pi
		phaseB = rng.float64() * 2.0 * math.Pi
	}

	base := uint32(len(sub.positions))
	stride := uint32(lonSegs + 1)

	for iy := 0; iy <= latSegs; iy++ {
		v := float64(iy) / float64(latSegs)
		theta := v * math.Pi
		sinT := math.Sin(theta)
		cosT := math.Cos(theta)

		for ix := 0; ix <= lonSegs; ix++ {
			u := float64(ix) / float64(lonSegs)
			phi := u * 2.0 * math.Pi
			nx := sinT * math.Cos(phi)
			ny := cosT
			nz := sinT * math.Sin(phi)

			rr := radius
			if jitter > 0 && iy > 0 && iy < latSegs {
				// Subtle deterministic cast-iron surface dimpling and equatorial mold seam.
				ripple := math.Sin(phi*3.0+phaseA)*math.Cos(theta*4.0+phaseB)*0.55 +
					math.Exp(-math.Pow((v-0.5)*14.0, 2.0))*0.45
				rr = radius * (1.0 + jitter*ripple)
			}

			sub.positions = append(sub.positions, math3d.Vec3{
				X: float32(center[0] + nx*rr),
				Y: float32(center[1] + ny*rr),
				Z: float32(center[2] + nz*rr),
			})
			sub.normals = append(sub.normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	for iy := 0; iy < latSegs; iy++ {
		for ix := 0; ix < lonSegs; ix++ {
			a := base + uint32(iy)*stride + uint32(ix)
			b := a + stride
			sub.indices = append(sub.indices, a, a+1, b, a+1, b+1, b)
		}
	}
}

// mcnbAddHemisphere builds a closed half-sphere whose dome points along axis
// and whose flat cut face is centered at center facing -axis.
func mcnbAddHemisphere(sub *mcnbSubmesh, center [3]float64, radius float64, axis [3]float64, latSegs, lonSegs int) {
	ax := mcnbNormalize3(axis)
	u, v := mcnbBasis(ax)

	base := uint32(len(sub.positions))
	stride := uint32(lonSegs + 1)

	for iy := 0; iy <= latSegs; iy++ {
		vf := float64(iy) / float64(latSegs)
		theta := vf * (math.Pi * 0.5)
		sinT := math.Sin(theta)
		cosT := math.Cos(theta)

		for ix := 0; ix <= lonSegs; ix++ {
			uf := float64(ix) / float64(lonSegs)
			phi := uf * 2.0 * math.Pi
			cPhi, sPhi := math.Cos(phi), math.Sin(phi)
			nx := ax[0]*cosT + (u[0]*cPhi+v[0]*sPhi)*sinT
			ny := ax[1]*cosT + (u[1]*cPhi+v[1]*sPhi)*sinT
			nz := ax[2]*cosT + (u[2]*cPhi+v[2]*sPhi)*sinT

			sub.positions = append(sub.positions, math3d.Vec3{
				X: float32(center[0] + nx*radius),
				Y: float32(center[1] + ny*radius),
				Z: float32(center[2] + nz*radius),
			})
			sub.normals = append(sub.normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(uf), Y: float32(vf)})
		}
	}

	for iy := 0; iy < latSegs; iy++ {
		for ix := 0; ix < lonSegs; ix++ {
			a := base + uint32(iy)*stride + uint32(ix)
			b := a + stride
			sub.indices = append(sub.indices, a, b, a+1, a+1, b, b+1)
		}
	}

	// Flat cut cap facing -ax.
	capN := [3]float64{-ax[0], -ax[1], -ax[2]}
	for ix := 0; ix < lonSegs; ix++ {
		phi0 := float64(ix) / float64(lonSegs) * 2.0 * math.Pi
		phi1 := float64(ix+1) / float64(lonSegs) * 2.0 * math.Pi
		p0 := [3]float64{
			center[0] + (u[0]*math.Cos(phi0)+v[0]*math.Sin(phi0))*radius,
			center[1] + (u[1]*math.Cos(phi0)+v[1]*math.Sin(phi0))*radius,
			center[2] + (u[2]*math.Cos(phi0)+v[2]*math.Sin(phi0))*radius,
		}
		p1 := [3]float64{
			center[0] + (u[0]*math.Cos(phi1)+v[0]*math.Sin(phi1))*radius,
			center[1] + (u[1]*math.Cos(phi1)+v[1]*math.Sin(phi1))*radius,
			center[2] + (u[2]*math.Cos(phi1)+v[2]*math.Sin(phi1))*radius,
		}
		sub.addTri(center, p1, p0, capN, capN, capN, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
	}
}

func mcnbAddCylinder(sub *mcnbSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	diff := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	length := mcnbLen3(diff)
	if length < 1e-9 || segs < 3 {
		return
	}
	ax := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mcnbBasis(ax)

	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		uf := float64(i) / float64(segs)
		phi := uf * 2.0 * math.Pi
		cPhi, sPhi := math.Cos(phi), math.Sin(phi)
		rx := u[0]*cPhi + v[0]*sPhi
		ry := u[1]*cPhi + v[1]*sPhi
		rz := u[2]*cPhi + v[2]*sPhi

		// Side normal accounting for taper slope.
		slope := (r0 - r1) / length
		n := mcnbNormalize3([3]float64{rx + ax[0]*slope, ry + ax[1]*slope, rz + ax[2]*slope})

		sub.positions = append(sub.positions,
			math3d.Vec3{X: float32(p0[0] + rx*r0), Y: float32(p0[1] + ry*r0), Z: float32(p0[2] + rz*r0)},
			math3d.Vec3{X: float32(p1[0] + rx*r1), Y: float32(p1[1] + ry*r1), Z: float32(p1[2] + rz*r1)},
		)
		nf := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
		sub.normals = append(sub.normals, nf, nf)
		sub.uvs = append(sub.uvs,
			math3d.Vec2{X: float32(uf), Y: 0},
			math3d.Vec2{X: float32(uf), Y: 1},
		)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 2
		sub.indices = append(sub.indices, a, b, a+1, a+1, b, b+1)
	}

	if cap0 && r0 > 1e-9 {
		n0 := [3]float64{-ax[0], -ax[1], -ax[2]}
		for i := 0; i < segs; i++ {
			phi0 := float64(i) / float64(segs) * 2.0 * math.Pi
			phi1 := float64(i+1) / float64(segs) * 2.0 * math.Pi
			q0 := [3]float64{
				p0[0] + (u[0]*math.Cos(phi0)+v[0]*math.Sin(phi0))*r0,
				p0[1] + (u[1]*math.Cos(phi0)+v[1]*math.Sin(phi0))*r0,
				p0[2] + (u[2]*math.Cos(phi0)+v[2]*math.Sin(phi0))*r0,
			}
			q1 := [3]float64{
				p0[0] + (u[0]*math.Cos(phi1)+v[0]*math.Sin(phi1))*r0,
				p0[1] + (u[1]*math.Cos(phi1)+v[1]*math.Sin(phi1))*r0,
				p0[2] + (u[2]*math.Cos(phi1)+v[2]*math.Sin(phi1))*r0,
			}
			sub.addTri(p0, q1, q0, n0, n0, n0, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		}
	}
	if cap1 && r1 > 1e-9 {
		for i := 0; i < segs; i++ {
			phi0 := float64(i) / float64(segs) * 2.0 * math.Pi
			phi1 := float64(i+1) / float64(segs) * 2.0 * math.Pi
			q0 := [3]float64{
				p1[0] + (u[0]*math.Cos(phi0)+v[0]*math.Sin(phi0))*r1,
				p1[1] + (u[1]*math.Cos(phi0)+v[1]*math.Sin(phi0))*r1,
				p1[2] + (u[2]*math.Cos(phi0)+v[2]*math.Sin(phi0))*r1,
			}
			q1 := [3]float64{
				p1[0] + (u[0]*math.Cos(phi1)+v[0]*math.Sin(phi1))*r1,
				p1[1] + (u[1]*math.Cos(phi1)+v[1]*math.Sin(phi1))*r1,
				p1[2] + (u[2]*math.Cos(phi1)+v[2]*math.Sin(phi1))*r1,
			}
			sub.addTri(p1, q0, q1, ax, ax, ax, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		}
	}
}

func mcnbAddTorus(sub *mcnbSubmesh, center, normal [3]float64, majorR, minorR float64, majSegs, minSegs int) {
	ax := mcnbNormalize3(normal)
	u, v := mcnbBasis(ax)

	base := uint32(len(sub.positions))
	stride := uint32(minSegs + 1)

	for i := 0; i <= majSegs; i++ {
		uf := float64(i) / float64(majSegs)
		phi := uf * 2.0 * math.Pi
		cPhi, sPhi := math.Cos(phi), math.Sin(phi)
		radDir := [3]float64{u[0]*cPhi + v[0]*sPhi, u[1]*cPhi + v[1]*sPhi, u[2]*cPhi + v[2]*sPhi}
		ringC := [3]float64{
			center[0] + radDir[0]*majorR,
			center[1] + radDir[1]*majorR,
			center[2] + radDir[2]*majorR,
		}

		for j := 0; j <= minSegs; j++ {
			vf := float64(j) / float64(minSegs)
			psi := vf * 2.0 * math.Pi
			cPsi, sPsi := math.Cos(psi), math.Sin(psi)
			nx := radDir[0]*cPsi + ax[0]*sPsi
			ny := radDir[1]*cPsi + ax[1]*sPsi
			nz := radDir[2]*cPsi + ax[2]*sPsi

			sub.positions = append(sub.positions, math3d.Vec3{
				X: float32(ringC[0] + nx*minorR),
				Y: float32(ringC[1] + ny*minorR),
				Z: float32(ringC[2] + nz*minorR),
			})
			sub.normals = append(sub.normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(uf), Y: float32(vf)})
		}
	}

	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			sub.indices = append(sub.indices, a, b, a+1, a+1, b, b+1)
		}
	}
}

func mcnbAddBarrel(sub *mcnbSubmesh, center [3]float64, radius, bulge, height float64, segs int) {
	rings := 8
	base := uint32(len(sub.positions))
	stride := uint32(segs + 1)

	for ir := 0; ir <= rings; ir++ {
		vf := float64(ir) / float64(rings)
		t := vf*2.0 - 1.0 // -1..+1
		y := center[1] + t*(height*0.5)
		rr := radius + bulge*(1.0-t*t)
		drdy := -2.0 * bulge * t / (height * 0.5)

		for is := 0; is <= segs; is++ {
			uf := float64(is) / float64(segs)
			phi := uf * 2.0 * math.Pi
			cPhi, sPhi := math.Cos(phi), math.Sin(phi)
			n := mcnbNormalize3([3]float64{cPhi, -drdy, sPhi})

			sub.positions = append(sub.positions, math3d.Vec3{
				X: float32(center[0] + cPhi*rr),
				Y: float32(y),
				Z: float32(center[2] + sPhi*rr),
			})
			sub.normals = append(sub.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(uf), Y: float32(vf)})
		}
	}

	for ir := 0; ir < rings; ir++ {
		for is := 0; is < segs; is++ {
			a := base + uint32(ir)*stride + uint32(is)
			b := a + stride
			sub.indices = append(sub.indices, a, b, a+1, a+1, b, b+1)
		}
	}

	// Top and bottom recessed barrel heads.
	topY := center[1] + height*0.5 - 0.06*height
	botY := center[1] - height*0.5 + 0.06*height
	topCenter := [3]float64{center[0], topY, center[2]}
	botCenter := [3]float64{center[0], botY, center[2]}
	for is := 0; is < segs; is++ {
		phi0 := float64(is) / float64(segs) * 2.0 * math.Pi
		phi1 := float64(is+1) / float64(segs) * 2.0 * math.Pi
		p0 := [3]float64{center[0] + math.Cos(phi0)*radius, topY, center[2] + math.Sin(phi0)*radius}
		p1 := [3]float64{center[0] + math.Cos(phi1)*radius, topY, center[2] + math.Sin(phi1)*radius}
		sub.addTri(topCenter, p1, p0, [3]float64{0, 1, 0}, [3]float64{0, 1, 0}, [3]float64{0, 1, 0}, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})

		q0 := [3]float64{center[0] + math.Cos(phi0)*radius, botY, center[2] + math.Sin(phi0)*radius}
		q1 := [3]float64{center[0] + math.Cos(phi1)*radius, botY, center[2] + math.Sin(phi1)*radius}
		sub.addTri(botCenter, q0, q1, [3]float64{0, -1, 0}, [3]float64{0, -1, 0}, [3]float64{0, -1, 0}, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
	}
}

func mcnbAddPrism(sub *mcnbSubmesh, center [3]float64, radius, height float64, sides int, phase float64) {
	if sides < 3 {
		return
	}
	y0 := center[1] - height*0.5
	y1 := center[1] + height*0.5
	topC := [3]float64{center[0], y1, center[2]}
	botC := [3]float64{center[0], y0, center[2]}

	for i := 0; i < sides; i++ {
		a0 := phase + float64(i)/float64(sides)*2.0*math.Pi
		a1 := phase + float64(i+1)/float64(sides)*2.0*math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		b0 := [3]float64{center[0] + c0*radius, y0, center[2] + s0*radius}
		b1 := [3]float64{center[0] + c1*radius, y0, center[2] + s1*radius}
		t0 := [3]float64{center[0] + c0*radius, y1, center[2] + s0*radius}
		t1 := [3]float64{center[0] + c1*radius, y1, center[2] + s1*radius}

		midA := 0.5 * (a0 + a1)
		sideN := [3]float64{math.Cos(midA), 0, math.Sin(midA)}
		sub.addQuad(b0, t0, t1, b1, sideN)
		sub.addTri(topC, t1, t0, [3]float64{0, 1, 0}, [3]float64{0, 1, 0}, [3]float64{0, 1, 0}, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		sub.addTri(botC, b0, b1, [3]float64{0, -1, 0}, [3]float64{0, -1, 0}, [3]float64{0, -1, 0}, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
	}
}

// --- Math, color, RNG, and file helpers ---

func mcnbLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mcnbNormalize3(v [3]float64) [3]float64 {
	l := mcnbLen3(v)
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mcnbCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcnbBasis(ax [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(ax[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mcnbNormalize3(mcnbCross(ref, ax))
	v := mcnbNormalize3(mcnbCross(ax, u))
	return u, v
}

func mcnbSRGBToLinear(c float64) float64 {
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

func mcnbHexVec4(r, g, b uint8) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(mcnbSRGBToLinear(float64(r) / 255.0)),
		Y: float32(mcnbSRGBToLinear(float64(g) / 255.0)),
		Z: float32(mcnbSRGBToLinear(float64(b) / 255.0)),
		W: 1.0,
	}
}

func mcnbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcnbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcnbCleanZero(v[0]), mcnbCleanZero(v[1]), mcnbCleanZero(v[2])}
}

type mcnbRNG struct {
	state uint64
}

func mcnbNewRNG(seed int64) *mcnbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcnbRNG{state: s}
}

func (r *mcnbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcnbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mcnbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcannonball-*.tmp")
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
