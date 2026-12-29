package meshte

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
	mtnsDefaultPreset    = "court"
	mtnsDefaultSurface   = "hard"
	mtnsDefaultWidth     = 10.97 // Regulation doubles court width (36 ft).
	mtnsDefaultNetHeight = 1.07  // Regulation net post height (42 in).
	mtnsDefaultBalls     = 12
	mtnsDefaultSeed      = int64(1)

	mtnsMinWidth     = 2.0
	mtnsMaxWidth     = 30.0
	mtnsMinNetHeight = 0.4
	mtnsMaxNetHeight = 3.0
	mtnsMinBalls     = 0
	mtnsMaxBalls     = 200

	mtnsBallRadius = 0.0335 // Regulation tennis ball radius (67 mm diameter).
	mtnsSlabHeight = 0.025  // Grounded court surface slab thickness.
)

var MeshtennisCommand = &clikit.Command{
	Name:    "meshtennis",
	Summary: "Generate procedural tennis court net, umpire chair, ball machine, and racket/ball prop GLBs (court, umpire, ballmachine, racketset, clay, grass)",
	Define:  mtnsDefine,
}

type mtnsOptions struct {
	Preset    string
	Width     float64
	NetHeight float64
	Umpire    bool
	Benches   bool
	Balls     int
	Surface   string
	Seed      int64
}

type mtnsReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Surface   string     `json:"surface"`
	Width     float64    `json:"width"`
	NetHeight float64    `json:"netHeight"`
	Umpire    bool       `json:"umpire"`
	Benches   bool       `json:"benches"`
	Balls     int        `json:"balls"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtnsResult struct {
	clikit.Result
	mtnsReport
}

func mtnsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		preset    string
		width     float64
		netHeight float64
		umpire    bool
		benches   bool
		balls     int
		surface   string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mtnsDefaultPreset, "tennis asset `style`: court, umpire, ballmachine, racketset, clay, or grass; kiln gen mesh tennisnet makes the net alone")
	fs.Float64Var(&width, "width", mtnsDefaultWidth, "court doubles `width` in meters (2..30)")
	fs.Float64Var(&netHeight, "net-height", mtnsDefaultNetHeight, "net post `height` in meters (0.4..3.0)")
	fs.BoolVar(&umpire, "umpire", false, "include an elevated umpire chair beside the net")
	fs.BoolVar(&benches, "benches", false, "include court-side player benches (enabled by default on clay and grass styles)")
	fs.IntVar(&balls, "balls", mtnsDefaultBalls, "number of optic-yellow tennis `balls` to scatter (0..200)")
	fs.StringVar(&surface, "surface", mtnsDefaultSurface, "court `surface` palette: hard, clay, grass, or indoor")
	fs.Int64Var(&seed, "seed", mtnsDefaultSeed, "deterministic PRNG `seed` for scattered balls and prop placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tennis takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tennis needs -o <output.glb>")
		}

		var (
			surfaceSet bool
			benchesSet bool
		)
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "surface":
				surfaceSet = true
			case "benches":
				benchesSet = true
			}
		})

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "court", "umpire", "ballmachine", "racketset", "clay", "grass":
		default:
			return clikit.Usagef("-style must be court, umpire, ballmachine, racketset, clay, or grass, got %q", preset)
		}

		if !surfaceSet {
			switch preset {
			case "clay":
				surface = "clay"
			case "grass":
				surface = "grass"
			}
		}
		surface = strings.ToLower(strings.TrimSpace(surface))
		switch surface {
		case "hard", "clay", "grass", "indoor":
		default:
			return clikit.Usagef("-surface must be hard, clay, grass, or indoor, got %q", surface)
		}

		if !benchesSet && (preset == "clay" || preset == "grass") {
			benches = true
		}

		if !mtnsIsFinite(width) || width < mtnsMinWidth || width > mtnsMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mtnsMinWidth, mtnsMaxWidth, width)
		}
		if !mtnsIsFinite(netHeight) || netHeight < mtnsMinNetHeight || netHeight > mtnsMaxNetHeight {
			return clikit.Usagef("-net-height must be in [%.1f, %.1f], got %v", mtnsMinNetHeight, mtnsMaxNetHeight, netHeight)
		}
		if balls < mtnsMinBalls || balls > mtnsMaxBalls {
			return clikit.Usagef("-balls must be in [%d, %d], got %d", mtnsMinBalls, mtnsMaxBalls, balls)
		}

		opts := mtnsOptions{
			Preset:    preset,
			Width:     width,
			NetHeight: netHeight,
			Umpire:    umpire,
			Benches:   benches,
			Balls:     balls,
			Surface:   surface,
			Seed:      seed,
		}

		rep, err := mtnsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtnsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshtennis"},
			mtnsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, surface=%s, width=%.2f, netHeight=%.2f, umpire=%t, benches=%t, balls=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Surface, rep.Width, rep.NetHeight, rep.Umpire, rep.Benches, rep.Balls, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mtnsMaterials struct {
	steel   *mtnsSubmesh
	tape    *mtnsSubmesh
	net     *mtnsSubmesh
	surface *mtnsSubmesh
	frame   *mtnsSubmesh
	ball    *mtnsSubmesh
}

func mtnsBuild(opts mtnsOptions) (*scenemodel.Built, mtnsReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mtnsDefaultPreset
	}
	switch preset {
	case "court", "umpire", "ballmachine", "racketset", "clay", "grass":
	default:
		return nil, mtnsReport{}, fmt.Errorf("gen mesh tennis: unsupported style %q", opts.Preset)
	}

	surface := strings.ToLower(strings.TrimSpace(opts.Surface))
	if surface == "" {
		switch preset {
		case "clay":
			surface = "clay"
		case "grass":
			surface = "grass"
		default:
			surface = mtnsDefaultSurface
		}
	}
	switch surface {
	case "hard", "clay", "grass", "indoor":
	default:
		return nil, mtnsReport{}, fmt.Errorf("gen mesh tennis: unsupported surface %q", opts.Surface)
	}

	if !mtnsIsFinite(opts.Width) || opts.Width < mtnsMinWidth || opts.Width > mtnsMaxWidth {
		return nil, mtnsReport{}, fmt.Errorf("gen mesh tennis: width out of range: %v", opts.Width)
	}
	if !mtnsIsFinite(opts.NetHeight) || opts.NetHeight < mtnsMinNetHeight || opts.NetHeight > mtnsMaxNetHeight {
		return nil, mtnsReport{}, fmt.Errorf("gen mesh tennis: net-height out of range: %v", opts.NetHeight)
	}
	if opts.Balls < mtnsMinBalls || opts.Balls > mtnsMaxBalls {
		return nil, mtnsReport{}, fmt.Errorf("gen mesh tennis: balls out of range: %d", opts.Balls)
	}

	mats := &mtnsMaterials{
		steel:   &mtnsSubmesh{},
		tape:    &mtnsSubmesh{},
		net:     &mtnsSubmesh{},
		surface: &mtnsSubmesh{},
		frame:   &mtnsSubmesh{},
		ball:    &mtnsSubmesh{},
	}
	rng := mtnsNewRNG(opts.Seed)

	switch preset {
	case "court", "clay", "grass":
		mtnsBuildCourtScene(opts, preset, rng, mats)
	case "umpire":
		mtnsBuildUmpireChair(mats, 0, 0, 0, 0)
		mtnsScatterBalls(mats, rng, opts.Balls, 0, 0.75, 1.85, 0.75, 1.85)
	case "ballmachine":
		mtnsBuildBallMachine(mats, rng, 0, 0, 0)
		mtnsScatterBalls(mats, rng, opts.Balls, 0, 0.55, 1.8, 0.55, 1.8)
	case "racketset":
		mtnsBuildRacketSet(mats, rng, opts.Balls)
	}

	// Ground the entire assembly cleanly so minY == 0.
	mtnsGroundAssembly(mats)

	surfCol, surfRough := mtnsSurfaceMaterial(surface)
	steelCol := math3d.Vec4{X: 0.12, Y: 0.25, Z: 0.17, W: 1.0} // Classic club green painted steel.
	frameCol := math3d.Vec4{X: 0.76, Y: 0.65, Z: 0.48, W: 1.0} // Warm slatted wood / anodized frame.
	frameMetal := float32(0.18)
	frameRough := float32(0.56)
	switch surface {
	case "hard":
		steelCol = math3d.Vec4{X: 0.11, Y: 0.20, Z: 0.28, W: 1.0}
		frameCol = math3d.Vec4{X: 0.75, Y: 0.78, Z: 0.81, W: 1.0} // Brushed aluminum frame.
		frameMetal = 0.72
		frameRough = 0.34
	case "indoor":
		steelCol = math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.24, W: 1.0}
		frameCol = math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.79, W: 1.0}
		frameMetal = 0.75
		frameRough = 0.32
	}

	matDefs := []struct {
		sub *mtnsSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "tennis_steel",
				BaseColor: steelCol,
				Roughness: 0.36,
				Metallic:  0.76,
			},
		},
		{
			sub: mats.tape,
			mat: scenemodel.Material{
				Name:      "tennis_tape",
				BaseColor: math3d.Vec4{X: 0.94, Y: 0.94, Z: 0.92, W: 1.0},
				Roughness: 0.64,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.net,
			mat: scenemodel.Material{
				Name:      "tennis_net",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.surface,
			mat: scenemodel.Material{
				Name:      "tennis_surface",
				BaseColor: surfCol,
				Roughness: surfRough,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "tennis_frame",
				BaseColor: frameCol,
				Roughness: frameRough,
				Metallic:  frameMetal,
			},
		},
		{
			sub: mats.ball,
			mat: scenemodel.Material{
				Name:      "tennis_ball",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.92, Z: 0.16, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.0,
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
	node := scene3d.NewNode("tennis")
	if err := root.AddChild(node); err != nil {
		return nil, mtnsReport{}, fmt.Errorf("gen mesh tennis: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"tennis": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "tennis",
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

	rep := mtnsReport{
		Preset:    preset,
		Surface:   surface,
		Width:     opts.Width,
		NetHeight: opts.NetHeight,
		Umpire:    opts.Umpire || preset == "umpire",
		Benches:   opts.Benches,
		Balls:     opts.Balls,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtnsCleanVec3(bMin),
		BoundsMax: mtnsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtnsWriteGLB(outPath string, opts mtnsOptions) (mtnsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtnsReport{}, errors.New("gen mesh tennis: output path is required")
	}
	built, rep, err := mtnsBuild(opts)
	if err != nil {
		return mtnsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtnsReport{}, fmt.Errorf("gen mesh tennis: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtnsReport{}, fmt.Errorf("gen mesh tennis: mkdir: %w", err)
	}
	if err := mtnsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtnsReport{}, fmt.Errorf("gen mesh tennis: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mtnsSurfaceMaterial(surface string) (math3d.Vec4, float32) {
	switch surface {
	case "clay":
		return math3d.Vec4{X: 0.72, Y: 0.35, Z: 0.21, W: 1.0}, 0.90
	case "grass":
		return math3d.Vec4{X: 0.22, Y: 0.48, Z: 0.20, W: 1.0}, 0.88
	case "indoor":
		return math3d.Vec4{X: 0.21, Y: 0.34, Z: 0.42, W: 1.0}, 0.68
	default: // hard
		return math3d.Vec4{X: 0.16, Y: 0.36, Z: 0.54, W: 1.0}, 0.76
	}
}

// mtnsBuildCourtScene builds the court apron, boundary trim lines, regulation net assembly,
// optional umpire chair, optional player benches, and scattered tennis balls.
func mtnsBuildCourtScene(opts mtnsOptions, preset string, rng *mtnsRNG, mats *mtnsMaterials) {
	w := opts.Width
	netH := opts.NetHeight
	postOffset := 0.914 // 3 ft outside doubles sidelines.
	postX := w*0.5 + postOffset
	singlesHalfW := (w * 0.5) * (8.23 / 10.97)
	singlesStickX := singlesHalfW + postOffset

	// Court surface slab and apron.
	apronDepth := 6.8
	if preset == "clay" || preset == "grass" {
		apronDepth = 13.4 // Covers both service boxes cleanly.
	}
	apronWidth := w + 4.8
	if opts.Umpire || opts.Benches {
		apronWidth = w + 6.4
	}
	baseY := mtnsSlabHeight
	mats.surface.addBox(0, baseY*0.5, 0, apronWidth, baseY, apronDepth)

	// Perimeter curb trim along court apron edges.
	curbH := 0.04
	curbT := 0.08
	mats.steel.addBox(0, curbH*0.5, apronDepth*0.5-curbT*0.5, apronWidth, curbH, curbT)
	mats.steel.addBox(0, curbH*0.5, -apronDepth*0.5+curbT*0.5, apronWidth, curbH, curbT)
	mats.steel.addBox(apronWidth*0.5-curbT*0.5, curbH*0.5, 0, curbT, curbH, apronDepth-2*curbT)
	mats.steel.addBox(-apronWidth*0.5+curbT*0.5, curbH*0.5, 0, curbT, curbH, apronDepth-2*curbT)

	// Court white boundary lines (raised slightly above slab to avoid z-fighting).
	lineY := baseY + 0.002
	lineH := 0.004
	lineW := 0.05
	lineLen := apronDepth - 0.5

	// Doubles sidelines.
	mats.tape.addBox(-w*0.5, lineY, 0, lineW, lineH, lineLen)
	mats.tape.addBox(w*0.5, lineY, 0, lineW, lineH, lineLen)

	// Singles sidelines.
	mats.tape.addBox(-singlesHalfW, lineY, 0, lineW, lineH, lineLen)
	mats.tape.addBox(singlesHalfW, lineY, 0, lineW, lineH, lineLen)

	// Center service line (between the two service lines).
	serviceDist := math.Min(6.40, lineLen*0.5-0.15)
	mats.tape.addBox(0, lineY, 0, lineW, lineH, serviceDist*2.0)

	// Service lines on both sides of the net when apron covers them.
	if serviceDist >= 2.5 {
		mats.tape.addBox(0, lineY, serviceDist, singlesHalfW*2.0+lineW, lineH, lineW)
		mats.tape.addBox(0, lineY, -serviceDist, singlesHalfW*2.0+lineW, lineH, lineW)
	}

	// Net assembly: posts, winch, headband tape, net mesh, center strap, singles sticks.
	mtnsBuildNetAssembly(mats, postX, singlesStickX, netH, baseY)

	// Optional umpire chair on the +X side beside the net post.
	if opts.Umpire {
		mtnsBuildUmpireChair(mats, postX+1.05, baseY, 0, -math.Pi*0.5)
	}

	// Optional player benches flanking the umpire area on the +X side.
	if opts.Benches {
		benchX := postX + 1.15
		benchZ := 2.15
		if apronDepth*0.5-1.1 < benchZ {
			benchZ = apronDepth*0.5 - 1.1
		}
		if benchZ < 1.35 {
			benchZ = 1.35
		}
		mtnsBuildBench(mats, benchX, baseY, -benchZ, -math.Pi*0.5)
		mtnsBuildBench(mats, benchX, baseY, benchZ, -math.Pi*0.5)
	}

	// Scatter tennis balls across the playing surface.
	if opts.Balls > 0 {
		mtnsScatterBalls(mats, rng, opts.Balls, baseY, 0.35, w*0.48, 0.35, apronDepth*0.44)
	}
}

func mtnsBuildNetAssembly(mats *mtnsMaterials, postX, singlesStickX, netH, baseY float64) {
	postR := 0.045
	postTop := baseY + netH + 0.04
	centerH := netH * (0.914 / 1.07)

	// Net sag curve: parabolic sag from netH at +/-postX down to centerH at x=0.
	netTopAt := func(x float64) float64 {
		t := x / postX
		if t < -1 {
			t = -1
		} else if t > 1 {
			t = 1
		}
		return baseY + centerH + (netH-centerH)*t*t
	}

	// Left and right steel net posts with base collars and finial caps.
	for _, sign := range []float64{-1, 1} {
		px := sign * postX
		// Base sleeve collar.
		mats.steel.addCylinderY(px, baseY, 0, postR*1.55, 0.06, 14)
		// Main post shaft.
		mats.steel.addCylinderY(px, baseY+0.04, 0, postR, postTop-(baseY+0.04), 14)
		// Top finial cap.
		mats.steel.addCylinderY(px, postTop, 0, postR*1.12, 0.025, 14)
		// Tension pulley wheel near top.
		mats.frame.addCylinderZ(px-sign*postR*0.9, baseY+netH-0.02, 0, 0.028, 0.022, 10)
	}

	// Winch crank handle on +X post.
	crankY := baseY + netH*0.62
	mats.frame.addBox(postX+postR+0.03, crankY, 0, 0.06, 0.09, 0.07)
	mats.frame.addCylinderX(postX+postR+0.06, crankY, 0, 0.012, 0.07, 8)
	mats.steel.addBox(postX+postR+0.13, crankY+0.055, 0, 0.018, 0.13, 0.022)
	mats.net.addCylinderX(postX+postR+0.14, crankY+0.11, 0, 0.014, 0.08, 8)

	// Net span between inner faces of posts.
	spanHalf := postX - postR - 0.02
	tapeH := 0.064
	tapeT := 0.018
	segs := 24

	// White top headband tape following sag profile + bottom hem tape.
	bottomY := baseY + 0.03
	for i := 0; i < segs; i++ {
		t0 := -1.0 + 2.0*float64(i)/float64(segs)
		t1 := -1.0 + 2.0*float64(i+1)/float64(segs)
		x0 := t0 * spanHalf
		x1 := t1 * spanHalf
		y0 := netTopAt(x0) - tapeH*0.5
		y1 := netTopAt(x1) - tapeH*0.5
		mats.tape.addBeam(x0, y0, 0, x1, y1, 0, tapeT, tapeH)

		// Bottom dark cable hem.
		mats.net.addBeam(x0, bottomY, 0, x1, bottomY, 0, 0.014, 0.022)
	}

	// Side binding tapes near posts.
	for _, sign := range []float64{-1, 1} {
		sx := sign * spanHalf
		topY := netTopAt(sx)
		mats.net.addBox(sx, (topY+bottomY)*0.5, 0, 0.035, topY-bottomY, 0.016)
	}

	// Horizontal net cords following the sag curve.
	hRows := 8
	for r := 1; r <= hRows; r++ {
		frac := float64(r) / float64(hRows+1)
		for i := 0; i < segs; i++ {
			t0 := -1.0 + 2.0*float64(i)/float64(segs)
			t1 := -1.0 + 2.0*float64(i+1)/float64(segs)
			x0 := t0 * spanHalf
			x1 := t1 * spanHalf
			y0 := bottomY + frac*(netTopAt(x0)-tapeH-bottomY)
			y1 := bottomY + frac*(netTopAt(x1)-tapeH-bottomY)
			mats.net.addBeam(x0, y0, 0, x1, y1, 0, 0.008, 0.008)
		}
	}

	// Vertical net cords.
	vCols := int(math.Round(spanHalf * 2.0 / 0.32))
	if vCols < 12 {
		vCols = 12
	}
	if vCols > 56 {
		vCols = 56
	}
	for c := 1; c < vCols; c++ {
		x := -spanHalf + (2.0*spanHalf)*float64(c)/float64(vCols)
		topY := netTopAt(x) - tapeH*0.95
		mats.net.addBox(x, (topY+bottomY)*0.5, 0, 0.007, topY-bottomY, 0.007)
	}

	// Center strap and ground anchor ring.
	centerTopY := netTopAt(0)
	mats.steel.addCylinderY(0, baseY, 0, 0.04, 0.012, 10)
	mats.tape.addBox(0, (centerTopY+baseY)*0.5, 0, 0.05, centerTopY-baseY, 0.022)
	mats.frame.addBox(0, baseY+0.28, 0, 0.06, 0.04, 0.028) // Tension buckle.

	// Singles sticks when they fit inside the net posts.
	if singlesStickX < postX-0.18 {
		for _, sign := range []float64{-1, 1} {
			sx := sign * singlesStickX
			stickTop := netTopAt(sx)
			mats.frame.addCylinderY(sx, baseY, 0, 0.016, stickTop-baseY, 8)
			mats.steel.addCylinderY(sx, baseY, 0, 0.028, 0.02, 8)
			mats.frame.addBox(sx, stickTop-0.015, 0, 0.045, 0.03, 0.045)
		}
	}
}

// mtnsBuildUmpireChair builds an elevated umpire chair with A-frame legs, ladder rungs,
// contoured seat, writing tablet armrest, and overhead sun canopy.
// yaw rotates the chair around Y (0 faces +Z).
func mtnsBuildUmpireChair(mats *mtnsMaterials, cx, baseY, cz, yaw float64) {
	tf := mtnsTransform{cx: cx, cy: baseY, cz: cz, yaw: yaw}

	// Chair dimensions (meters).
	seatY := 1.82
	seatW := 0.56
	seatD := 0.50
	frontFootZ := 0.56
	backFootZ := -0.58
	frontTopZ := 0.25
	backTopZ := -0.25
	legHalfW := 0.34
	footHalfW := 0.44
	legR := 0.022

	// Four splayed A-frame tubular legs + rubber feet pads.
	legs := [][2][3]float64{
		{{-footHalfW, 0, frontFootZ}, {-legHalfW, seatY, frontTopZ}},
		{{footHalfW, 0, frontFootZ}, {legHalfW, seatY, frontTopZ}},
		{{-footHalfW, 0, backFootZ}, {-legHalfW, seatY, backTopZ}},
		{{footHalfW, 0, backFootZ}, {legHalfW, seatY, backTopZ}},
	}
	for _, lg := range legs {
		p0 := tf.pt(lg[0][0], lg[0][1], lg[0][2])
		p1 := tf.pt(lg[1][0], lg[1][1], lg[1][2])
		mats.frame.addStrut(p0, p1, legR, 10)
		// Rubber foot pad.
		mats.net.addCylinderY(p0[0], p0[1], p0[2], legR*1.7, 0.03, 10)
	}

	// Side horizontal braces and rear cross-braces.
	for _, frac := range []float64{0.25, 0.58, 0.92} {
		wAt := footHalfW + (legHalfW-footHalfW)*frac
		zF := frontFootZ + (frontTopZ-frontFootZ)*frac
		zB := backFootZ + (backTopZ-backFootZ)*frac
		y := seatY * frac
		for _, sign := range []float64{-1, 1} {
			mats.frame.addStrut(tf.pt(sign*wAt, y, zB), tf.pt(sign*wAt, y, zF), 0.015, 8)
		}
		// Rear horizontal tie bar.
		mats.frame.addStrut(tf.pt(-wAt, y, zB), tf.pt(wAt, y, zB), 0.015, 8)
	}

	// Front ladder rungs (5 steps).
	rungs := 5
	for i := 1; i <= rungs; i++ {
		frac := float64(i) / float64(rungs+1)
		y := seatY * frac
		wAt := footHalfW + (legHalfW-footHalfW)*frac
		zF := frontFootZ + (frontTopZ-frontFootZ)*frac
		mats.steel.addStrut(tf.pt(-wAt, y, zF), tf.pt(wAt, y, zF), 0.016, 8)
	}

	// Footrest step plate near top front.
	footRestY := seatY - 0.42
	footRestZ := frontFootZ + (frontTopZ-frontFootZ)*(footRestY/seatY) + 0.06
	tf.addBox(mats.steel, 0, footRestY, footRestZ, seatW+0.12, 0.03, 0.18)

	// Seat frame and cushion.
	tf.addBox(mats.frame, 0, seatY, 0, seatW+0.10, 0.05, seatD+0.08)
	tf.addBox(mats.steel, 0, seatY+0.055, 0.01, seatW, 0.06, seatD)

	// Backrest uprights and backrest panel.
	backH := 0.58
	for _, sign := range []float64{-1, 1} {
		p0 := tf.pt(sign*legHalfW, seatY, backTopZ)
		p1 := tf.pt(sign*legHalfW, seatY+backH, backTopZ-0.06)
		mats.frame.addStrut(p0, p1, 0.018, 8)
	}
	tf.addBox(mats.steel, 0, seatY+backH*0.58, backTopZ-0.03, seatW, 0.36, 0.05)

	// Armrests.
	armY := seatY + 0.28
	for _, sign := range []float64{-1, 1} {
		// Vertical front armrest post.
		mats.frame.addStrut(tf.pt(sign*legHalfW, seatY, frontTopZ), tf.pt(sign*legHalfW, armY, frontTopZ), 0.016, 8)
		// Horizontal armrest bar.
		tf.addBox(mats.frame, sign*legHalfW, armY+0.015, 0.02, 0.06, 0.035, seatD+0.08)
	}

	// Writing tablet / clipboard mounted on right armrest (+X in local frame).
	tf.addBox(mats.tape, legHalfW-0.02, armY+0.05, frontTopZ+0.08, 0.26, 0.022, 0.32)
	tf.addBox(mats.steel, legHalfW-0.02, armY+0.066, frontTopZ+0.20, 0.10, 0.015, 0.03) // Clipboard clip.

	// Sun canopy support uprights and angled overhead awning.
	canopyBackY := seatY + 1.24
	canopyFrontY := seatY + 1.38
	for _, sign := range []float64{-1, 1} {
		mats.frame.addStrut(tf.pt(sign*legHalfW, seatY+backH-0.05, backTopZ-0.05), tf.pt(sign*legHalfW, canopyBackY, backTopZ-0.08), 0.016, 8)
		// Canopy side cantilever rails.
		mats.frame.addStrut(tf.pt(sign*legHalfW, canopyBackY, backTopZ-0.08), tf.pt(sign*legHalfW, canopyFrontY, frontTopZ+0.32), 0.014, 8)
	}
	// Canopy crossbars.
	mats.frame.addStrut(tf.pt(-legHalfW, canopyBackY, backTopZ-0.08), tf.pt(legHalfW, canopyBackY, backTopZ-0.08), 0.014, 8)
	mats.frame.addStrut(tf.pt(-legHalfW, canopyFrontY, frontTopZ+0.32), tf.pt(legHalfW, canopyFrontY, frontTopZ+0.32), 0.014, 8)

	// Canopy fabric awning (sloped slightly upward toward front) + front valance.
	canopyW := seatW + 0.32
	tf.addSlopedPanel(mats.tape, 0, canopyBackY+0.02, backTopZ-0.12, canopyFrontY+0.02, frontTopZ+0.36, canopyW, 0.022)
	tf.addBox(mats.tape, 0, canopyFrontY-0.05, frontTopZ+0.35, canopyW, 0.11, 0.018)
}

// mtnsBuildBench builds a slatted player bench grounded at baseY.
// yaw rotates the bench around Y (0 faces +Z).
func mtnsBuildBench(mats *mtnsMaterials, cx, baseY, cz, yaw float64) {
	tf := mtnsTransform{cx: cx, cy: baseY, cz: cz, yaw: yaw}

	benchLen := 1.90
	seatY := 0.45
	seatD := 0.44
	backH := 0.44

	// Three steel leg frames along the bench length.
	for _, lx := range []float64{-benchLen * 0.42, 0, benchLen * 0.42} {
		// Front and back legs.
		tf.addBox(mats.steel, lx, seatY*0.5, seatD*0.42, 0.045, seatY, 0.045)
		tf.addBox(mats.steel, lx, (seatY+backH)*0.5, -seatD*0.44, 0.045, seatY+backH, 0.045)
		// Seat support crossbar.
		tf.addBox(mats.steel, lx, seatY-0.025, 0, 0.04, 0.04, seatD)
		// Ground foot bar.
		tf.addBox(mats.steel, lx, 0.02, 0, 0.05, 0.04, seatD+0.06)
	}

	// Slatted bench seat (4 slats).
	for i := 0; i < 4; i++ {
		sz := -seatD*0.36 + float64(i)*(seatD*0.72/3.0)
		tf.addBox(mats.frame, 0, seatY+0.018, sz, benchLen, 0.032, 0.085)
	}

	// Slatted backrest (3 slats).
	for i := 0; i < 3; i++ {
		sy := seatY + 0.14 + float64(i)*0.125
		tf.addBox(mats.frame, 0, sy, -seatD*0.41, benchLen, 0.085, 0.03)
	}
}

// mtnsBuildBallMachine builds a wheeled tennis ball pitching machine with a loaded hopper.
func mtnsBuildBallMachine(mats *mtnsMaterials, rng *mtnsRNG, cx, baseY, cz float64) {
	tf := mtnsTransform{cx: cx, cy: baseY, cz: cz, yaw: 0}

	wheelR := 0.105
	wheelT := 0.048
	bodyW := 0.44
	bodyH := 0.42
	bodyD := 0.54
	bodyBaseY := 0.06

	// Rear wheels on axle.
	axleY := wheelR
	axleZ := -bodyD*0.5 + 0.11
	mats.frame.addCylinderX(cx-bodyW*0.5-wheelT, baseY+axleY, cz+axleZ, 0.015, bodyW+2*wheelT, 10)
	for _, sign := range []float64{-1, 1} {
		wx := cx + sign*(bodyW*0.5+wheelT*0.5+0.008)
		mats.net.addCylinderX(wx-wheelT*0.5, baseY+axleY, cz+axleZ, wheelR, wheelT, 18)
		mats.frame.addCylinderX(wx-wheelT*0.52, baseY+axleY, cz+axleZ, wheelR*0.48, wheelT*1.04, 12)
	}

	// Front rubber stabilizer feet grounded at baseY.
	for _, sign := range []float64{-1, 1} {
		tf.addBox(mats.net, sign*(bodyW*0.36), bodyBaseY*0.5, bodyD*0.34, 0.06, bodyBaseY, 0.06)
	}

	// Main chassis housing.
	tf.addBox(mats.steel, 0, bodyBaseY+bodyH*0.5, 0, bodyW, bodyH, bodyD)

	// Front pitching aperture bezel and recessed chute (+Z face).
	chuteY := bodyBaseY + bodyH*0.54
	tf.addBox(mats.frame, 0, chuteY, bodyD*0.5+0.015, 0.22, 0.18, 0.03)
	tf.addBox(mats.net, 0, chuteY, bodyD*0.5+0.025, 0.15, 0.12, 0.025)

	// Control panel on rear/upper face (-Z face).
	panelY := bodyBaseY + bodyH*0.66
	tf.addBox(mats.frame, 0, panelY, -bodyD*0.5-0.012, 0.30, 0.16, 0.024)
	for i := -1; i <= 1; i++ {
		mats.tape.addCylinderZ(cx+float64(i)*0.08, baseY+panelY, cz-bodyD*0.5-0.032, 0.022, 0.02, 10)
	}

	// Retractable telescoping handle at rear (-Z).
	handleTopY := bodyBaseY + bodyH + 0.52
	for _, sign := range []float64{-1, 1} {
		mats.frame.addCylinderY(cx+sign*0.14, baseY+bodyBaseY+bodyH*0.4, cz-bodyD*0.5-0.028, 0.012, handleTopY-(bodyBaseY+bodyH*0.4), 8)
	}
	tf.addBox(mats.net, 0, handleTopY, -bodyD*0.5-0.028, 0.32, 0.035, 0.035)

	// Open-top flared ball hopper mounted on top of chassis.
	hopBaseY := bodyBaseY + bodyH
	hopH := 0.32
	wallT := 0.02
	hopW := bodyW + 0.06
	hopD := bodyD + 0.04
	// Four hopper walls.
	tf.addBox(mats.steel, 0, hopBaseY+hopH*0.5, hopD*0.5-wallT*0.5, hopW, hopH, wallT)
	tf.addBox(mats.steel, 0, hopBaseY+hopH*0.5, -hopD*0.5+wallT*0.5, hopW, hopH, wallT)
	tf.addBox(mats.steel, hopW*0.5-wallT*0.5, hopBaseY+hopH*0.5, 0, wallT, hopH, hopD-2*wallT)
	tf.addBox(mats.steel, -hopW*0.5+wallT*0.5, hopBaseY+hopH*0.5, 0, wallT, hopH, hopD-2*wallT)
	// Top rim accent trim.
	tf.addBox(mats.tape, 0, hopBaseY+hopH+0.01, hopD*0.5-wallT*0.5, hopW+0.01, 0.02, wallT+0.01)
	tf.addBox(mats.tape, 0, hopBaseY+hopH+0.01, -hopD*0.5+wallT*0.5, hopW+0.01, 0.02, wallT+0.01)
	tf.addBox(mats.tape, hopW*0.5-wallT*0.5, hopBaseY+hopH+0.01, 0, wallT+0.01, 0.02, hopD+0.01)
	tf.addBox(mats.tape, -hopW*0.5+wallT*0.5, hopBaseY+hopH+0.01, 0, wallT+0.01, 0.02, hopD+0.01)

	// Load the hopper with layered optic-yellow tennis balls.
	mtnsFillHopperBalls(mats, rng, cx, baseY+hopBaseY+0.04, cz, hopW-0.09, hopD-0.09, 3)
}

// mtnsBuildRacketSet builds a pair of tennis rackets, a wire ball hopper basket, and scattered balls.
func mtnsBuildRacketSet(mats *mtnsMaterials, rng *mtnsRNG, balls int) {
	// Wire-frame ball hopper basket at origin.
	mtnsBuildHopperBasket(mats, rng, 0, 0, 0)

	// First racket resting flat on the ground beside the hopper.
	mtnsBuildRacketFlat(mats, -0.52, 0, 0.22, 0.35)

	// Second racket resting at a crossed angle nearby.
	mtnsBuildRacketFlat(mats, 0.56, 0, 0.16, -0.55)

	// Scattered tennis balls around the set.
	mtnsScatterBalls(mats, rng, balls, 0, 0.36, 1.35, 0.36, 1.35)
}

// mtnsBuildHopperBasket builds a wire-frame tennis ball hopper with foldable legs and handle.
func mtnsBuildHopperBasket(mats *mtnsMaterials, rng *mtnsRNG, cx, baseY, cz float64) {
	legH := 0.42
	cageW := 0.34
	cageD := 0.34
	cageH := 0.30
	wireR := 0.006

	// Four U-shaped foldable steel legs grounded at baseY.
	for _, sign := range []float64{-1, 1} {
		x := cx + sign*(cageW*0.5+0.02)
		pFL := [3]float64{x, baseY, cz + cageD*0.55}
		pBL := [3]float64{x, baseY, cz - cageD*0.55}
		pFT := [3]float64{x, baseY + legH + cageH*0.4, cz + cageD*0.42}
		pBT := [3]float64{x, baseY + legH + cageH*0.4, cz - cageD*0.42}
		mats.frame.addStrut(pFL, pFT, 0.009, 8)
		mats.frame.addStrut(pBL, pBT, 0.009, 8)
		mats.frame.addStrut(pFL, pBL, 0.009, 8) // Ground runner bar.
	}

	// Wire basket cage bottom, top rim, corner posts, and vertical/horizontal bars.
	cageBottomY := baseY + legH
	cageTopY := cageBottomY + cageH

	// Corner posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := [3]float64{cx + sx*cageW*0.5, cageBottomY, cz + sz*cageD*0.5}
			p1 := [3]float64{cx + sx*cageW*0.5, cageTopY, cz + sz*cageD*0.5}
			mats.steel.addStrut(p0, p1, wireR*1.2, 6)
		}
	}

	// Horizontal perimeter rings (bottom, mid, top).
	for _, y := range []float64{cageBottomY, cageBottomY + cageH*0.33, cageBottomY + cageH*0.66, cageTopY} {
		c00 := [3]float64{cx - cageW*0.5, y, cz - cageD*0.5}
		c10 := [3]float64{cx + cageW*0.5, y, cz - cageD*0.5}
		c11 := [3]float64{cx + cageW*0.5, y, cz + cageD*0.5}
		c01 := [3]float64{cx - cageW*0.5, y, cz + cageD*0.5}
		mats.steel.addStrut(c00, c10, wireR, 6)
		mats.steel.addStrut(c10, c11, wireR, 6)
		mats.steel.addStrut(c11, c01, wireR, 6)
		mats.steel.addStrut(c01, c00, wireR, 6)
	}

	// Bottom pickup wire slats.
	for i := -2; i <= 2; i++ {
		x := cx + float64(i)*(cageW*0.18)
		mats.steel.addStrut([3]float64{x, cageBottomY, cz - cageD*0.5}, [3]float64{x, cageBottomY, cz + cageD*0.5}, wireR, 6)
	}

	// Side vertical wire bars.
	for i := -2; i <= 2; i++ {
		off := float64(i) * (cageW * 0.18)
		for _, sign := range []float64{-1, 1} {
			mats.steel.addStrut(
				[3]float64{cx + off, cageBottomY, cz + sign*cageD*0.5},
				[3]float64{cx + off, cageTopY, cz + sign*cageD*0.5},
				wireR*0.85, 6,
			)
			mats.steel.addStrut(
				[3]float64{cx + sign*cageW*0.5, cageBottomY, cz + off},
				[3]float64{cx + sign*cageW*0.5, cageTopY, cz + off},
				wireR*0.85, 6,
			)
		}
	}

	// Top carry handle arch.
	handleY := cageTopY + 0.18
	mats.frame.addStrut([3]float64{cx - cageW*0.5, cageTopY, cz}, [3]float64{cx - cageW*0.42, handleY, cz}, 0.008, 6)
	mats.frame.addStrut([3]float64{cx + cageW*0.5, cageTopY, cz}, [3]float64{cx + cageW*0.42, handleY, cz}, 0.008, 6)
	mats.net.addStrut([3]float64{cx - cageW*0.42, handleY, cz}, [3]float64{cx + cageW*0.42, handleY, cz}, 0.013, 8)

	// Fill basket with optic-yellow tennis balls.
	mtnsFillHopperBalls(mats, rng, cx, cageBottomY+0.02, cz, cageW-0.06, cageD-0.06, 3)
}

// mtnsBuildRacketFlat builds a tennis racket lying flat on y=baseY, centered near (cx, cz), rotated by yaw.
func mtnsBuildRacketFlat(mats *mtnsMaterials, cx, baseY, cz, yaw float64) {
	tf := mtnsTransform{cx: cx, cy: baseY, cz: cz, yaw: yaw}

	beamR := 0.012
	midY := beamR + 0.006 // Grounded so bottom of grip/head rests at y=baseY.

	// Oval head hoop centered at local z = +0.17, semi-axes rx=0.135, rz=0.175.
	headCenterZ := 0.17
	rx := 0.135
	rz := 0.175
	ringSegs := 28
	for i := 0; i < ringSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(ringSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(ringSegs)
		p0 := tf.pt(rx*math.Cos(a0), midY, headCenterZ+rz*math.Sin(a0))
		p1 := tf.pt(rx*math.Cos(a1), midY, headCenterZ+rz*math.Sin(a1))
		mats.steel.addStrut(p0, p1, beamR, 8)
	}

	// Bumper guard highlight at top of hoop.
	for i := 4; i < 10; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(ringSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(ringSegs)
		p0 := tf.pt((rx+0.004)*math.Cos(a0), midY, headCenterZ+(rz+0.004)*math.Sin(a0))
		p1 := tf.pt((rx+0.004)*math.Cos(a1), midY, headCenterZ+(rz+0.004)*math.Sin(a1))
		mats.net.addStrut(p0, p1, beamR*0.65, 6)
	}

	// String bed (mains and crosses inside the ellipse).
	stringR := 0.0022
	for i := -5; i <= 5; i++ {
		x := float64(i) * (rx * 0.165)
		ratio := x / rx
		if math.Abs(ratio) >= 0.96 {
			continue
		}
		dz := rz * math.Sqrt(1.0-ratio*ratio)
		p0 := tf.pt(x, midY, headCenterZ-dz)
		p1 := tf.pt(x, midY, headCenterZ+dz)
		mats.net.addStrut(p0, p1, stringR, 4)
	}
	for i := -6; i <= 6; i++ {
		zOff := float64(i) * (rz * 0.145)
		ratio := zOff / rz
		if math.Abs(ratio) >= 0.96 {
			continue
		}
		dx := rx * math.Sqrt(1.0-ratio*ratio)
		p0 := tf.pt(-dx, midY, headCenterZ+zOff)
		p1 := tf.pt(dx, midY, headCenterZ+zOff)
		mats.net.addStrut(p0, p1, stringR, 4)
	}

	// Open V-shaped throat struts and throat bridge bar.
	throatNeckZ := -0.14
	for _, sign := range []float64{-1, 1} {
		pHead := tf.pt(sign*rx*0.58, midY, headCenterZ-rz*0.80)
		pNeck := tf.pt(sign*0.016, midY, throatNeckZ)
		mats.steel.addStrut(pHead, pNeck, beamR*0.88, 8)
	}
	mats.steel.addStrut(
		tf.pt(-rx*0.42, midY, headCenterZ-rz*0.88),
		tf.pt(rx*0.42, midY, headCenterZ-rz*0.88),
		beamR*0.8, 8,
	)

	// Wrapped grip handle and butt cap.
	gripEndZ := -0.34
	mats.tape.addStrut(tf.pt(0, midY, throatNeckZ), tf.pt(0, midY, gripEndZ), 0.017, 8)
	mats.net.addStrut(tf.pt(0, midY, gripEndZ), tf.pt(0, midY, gripEndZ-0.018), 0.020, 8)
}

func mtnsFillHopperBalls(mats *mtnsMaterials, rng *mtnsRNG, cx, startY, cz, spanX, spanZ float64, layers int) {
	step := mtnsBallRadius * 2.15
	nx := int(math.Floor(spanX / step))
	nz := int(math.Floor(spanZ / step))
	if nx < 1 {
		nx = 1
	}
	if nz < 1 {
		nz = 1
	}
	for layer := 0; layer < layers; layer++ {
		y := startY + mtnsBallRadius + float64(layer)*(mtnsBallRadius*1.78)
		for ix := 0; ix < nx; ix++ {
			for iz := 0; iz < nz; iz++ {
				jx := (rng.float64() - 0.5) * 0.014
				jz := (rng.float64() - 0.5) * 0.014
				bx := cx - (float64(nx-1)*step)*0.5 + float64(ix)*step + jx
				bz := cz - (float64(nz-1)*step)*0.5 + float64(iz)*step + jz
				mtnsAddTennisBall(mats, bx, y, bz)
			}
		}
	}
}

func mtnsScatterBalls(mats *mtnsMaterials, rng *mtnsRNG, count int, baseY, minR, maxX, minZ, maxZ float64) {
	if count <= 0 {
		return
	}
	placed := make([][2]float64, 0, count)
	minDistSq := (mtnsBallRadius * 2.6) * (mtnsBallRadius * 2.6)

	for i := 0; i < count; i++ {
		var bx, bz float64
		for attempt := 0; attempt < 24; attempt++ {
			bx = (rng.float64()*2.0 - 1.0) * maxX
			bz = (rng.float64()*2.0 - 1.0) * maxZ
			if math.Abs(bz) < minZ && math.Abs(bx) < minR {
				if bz >= 0 {
					bz = minZ + rng.float64()*0.3
				} else {
					bz = -minZ - rng.float64()*0.3
				}
			}
			// Keep balls slightly away from exact net plane z=0 on court presets.
			if math.Abs(bz) < 0.16 {
				if bz >= 0 {
					bz = 0.16 + rng.float64()*0.25
				} else {
					bz = -0.16 - rng.float64()*0.25
				}
			}
			ok := true
			for _, prev := range placed {
				dx := bx - prev[0]
				dz := bz - prev[1]
				if dx*dx+dz*dz < minDistSq {
					ok = false
					break
				}
			}
			if ok {
				break
			}
		}
		placed = append(placed, [2]float64{bx, bz})
		mtnsAddTennisBall(mats, bx, baseY+mtnsBallRadius, bz)
	}
}

func mtnsAddTennisBall(mats *mtnsMaterials, cx, cy, cz float64) {
	mats.ball.addUVSphere(cx, cy, cz, mtnsBallRadius, 10, 6)
}

func mtnsGroundAssembly(mats *mtnsMaterials) {
	subs := []*mtnsSubmesh{mats.steel, mats.tape, mats.net, mats.surface, mats.frame, mats.ball}
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-6 {
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

// mtnsTransform maps local coordinates around (cx, cy, cz) rotated by yaw around Y.
type mtnsTransform struct {
	cx, cy, cz float64
	yaw        float64
}

func (t mtnsTransform) pt(x, y, z float64) [3]float64 {
	c := math.Cos(t.yaw)
	s := math.Sin(t.yaw)
	rx := x*c + z*s
	rz := -x*s + z*c
	return [3]float64{t.cx + rx, t.cy + y, t.cz + rz}
}

func (t mtnsTransform) dir(x, y, z float64) [3]float64 {
	c := math.Cos(t.yaw)
	s := math.Sin(t.yaw)
	return [3]float64{x*c + z*s, y, -x*s + z*c}
}

func (t mtnsTransform) addBox(m *mtnsSubmesh, lx, ly, lz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8][3]float64{
		t.pt(lx-hx, ly-hy, lz-hz), // 0
		t.pt(lx+hx, ly-hy, lz-hz), // 1
		t.pt(lx+hx, ly+hy, lz-hz), // 2
		t.pt(lx-hx, ly+hy, lz-hz), // 3
		t.pt(lx-hx, ly-hy, lz+hz), // 4
		t.pt(lx+hx, ly-hy, lz+hz), // 5
		t.pt(lx+hx, ly+hy, lz+hz), // 6
		t.pt(lx-hx, ly+hy, lz+hz), // 7
	}
	faces := [6]struct {
		idx [4]int
		n   [3]float64
	}{
		{[4]int{4, 5, 6, 7}, t.dir(0, 0, 1)},  // +Z
		{[4]int{1, 0, 3, 2}, t.dir(0, 0, -1)}, // -Z
		{[4]int{5, 1, 2, 6}, t.dir(1, 0, 0)},  // +X
		{[4]int{0, 4, 7, 3}, t.dir(-1, 0, 0)}, // -X
		{[4]int{7, 6, 2, 3}, t.dir(0, 1, 0)},  // +Y
		{[4]int{0, 1, 5, 4}, t.dir(0, -1, 0)}, // -Y
	}
	for _, f := range faces {
		m.addQuad(corners[f.idx[0]], corners[f.idx[1]], corners[f.idx[2]], corners[f.idx[3]], f.n)
	}
}

func (t mtnsTransform) addSlopedPanel(m *mtnsSubmesh, lx, yBack, zBack, yFront, zFront, width, thickness float64) {
	hw := width * 0.5
	ht := thickness * 0.5
	dy := yFront - yBack
	dz := zFront - zBack
	// Upward normal perpendicular to slope in YZ plane.
	nx, ny, nz := mtnsNormalize3(0, dz, -dy)
	up := [3]float64{nx * ht, ny * ht, nz * ht}

	p0 := t.pt(lx-hw, yBack-up[1], zBack-up[2])
	p1 := t.pt(lx+hw, yBack-up[1], zBack-up[2])
	p2 := t.pt(lx+hw, yBack+up[1], zBack+up[2])
	p3 := t.pt(lx-hw, yBack+up[1], zBack+up[2])
	p4 := t.pt(lx-hw, yFront-up[1], zFront-up[2])
	p5 := t.pt(lx+hw, yFront-up[1], zFront-up[2])
	p6 := t.pt(lx+hw, yFront+up[1], zFront+up[2])
	p7 := t.pt(lx-hw, yFront+up[1], zFront+up[2])

	nTop := t.dir(nx, ny, nz)
	nBot := t.dir(-nx, -ny, -nz)
	fx, fy, fz := mtnsNormalize3(0, dy, dz)
	nFront := t.dir(fx, fy, fz)
	nBack := t.dir(-fx, -fy, -fz)
	nRight := t.dir(1, 0, 0)
	nLeft := t.dir(-1, 0, 0)

	m.addQuad(p7, p6, p2, p3, nTop)
	m.addQuad(p0, p1, p5, p4, nBot)
	m.addQuad(p4, p5, p6, p7, nFront)
	m.addQuad(p1, p0, p3, p2, nBack)
	m.addQuad(p5, p1, p2, p6, nRight)
	m.addQuad(p0, p4, p7, p3, nLeft)
}

// mtnsSubmesh accumulates indexed triangles with unit normals and UVs.
type mtnsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtnsSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtnsNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtnsSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtnsSubmesh) addQuad(p0, p1, p2, p3, n [3]float64) {
	i0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 1, 1)
	i3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mtnsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	tf := mtnsTransform{cx: cx, cy: cy, cz: cz, yaw: 0}
	tf.addBox(m, 0, 0, 0, sx, sy, sz)
}

// addBeam adds a rectangular beam from (x0,y0,z0) to (x1,y1,z1) with thickness tZ along Z and height hY in the XY plane.
func (m *mtnsSubmesh) addBeam(x0, y0, z0, x1, y1, z1, tZ, hY float64) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	tx, ty := dx/length, dy/length
	// Perpendicular in XY plane.
	ux, uy := -ty, tx
	hh := hY * 0.5
	ht := tZ * 0.5

	p00 := [3]float64{x0 - ux*hh, y0 - uy*hh, z0 - ht}
	p10 := [3]float64{x1 - ux*hh, y1 - uy*hh, z1 - ht}
	p11 := [3]float64{x1 + ux*hh, y1 + uy*hh, z1 - ht}
	p01 := [3]float64{x0 + ux*hh, y0 + uy*hh, z0 - ht}

	q00 := [3]float64{x0 - ux*hh, y0 - uy*hh, z0 + ht}
	q10 := [3]float64{x1 - ux*hh, y1 - uy*hh, z1 + ht}
	q11 := [3]float64{x1 + ux*hh, y1 + uy*hh, z1 + ht}
	q01 := [3]float64{x0 + ux*hh, y0 + uy*hh, z0 + ht}

	m.addQuad(q00, q10, q11, q01, [3]float64{0, 0, 1})
	m.addQuad(p10, p00, p01, p11, [3]float64{0, 0, -1})
	m.addQuad(q01, q11, p11, p01, [3]float64{ux, uy, 0})
	m.addQuad(p00, p10, q10, q00, [3]float64{-ux, -uy, 0})
	m.addQuad(q10, p10, p11, q11, [3]float64{tx, ty, 0})
	m.addQuad(p00, q00, q01, p01, [3]float64{-tx, -ty, 0})
}

func (m *mtnsSubmesh) addCylinderY(cx, baseY, cz, radius, height float64, segs int) {
	m.addStrut([3]float64{cx, baseY, cz}, [3]float64{cx, baseY + height, cz}, radius, segs)
}

func (m *mtnsSubmesh) addCylinderX(startX, cy, cz, radius, length float64, segs int) {
	m.addStrut([3]float64{startX, cy, cz}, [3]float64{startX + length, cy, cz}, radius, segs)
}

func (m *mtnsSubmesh) addCylinderZ(cx, cy, startZ, radius, length float64, segs int) {
	m.addStrut([3]float64{cx, cy, startZ}, [3]float64{cx, cy, startZ + length}, radius, segs)
}

// addStrut adds a capped cylinder between p0 and p1 with given radius and radial segment count.
func (m *mtnsSubmesh) addStrut(p0, p1 [3]float64, radius float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || radius <= 0 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Choose a reference vector not parallel to axis.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	// u = normalize(cross(ref, a)), v = cross(a, u)
	ux, uy, uz := mtnsNormalize3(refY*az-refZ*ay, refZ*ax-refX*az, refX*ay-refY*ax)
	vx, vy, vz := ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uFrac := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * uFrac
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ux*ca + vx*sa
		ny := uy*ca + vy*sa
		nz := uz*ca + vz*sa
		ring0[i] = m.addVertex(p0[0]+nx*radius, p0[1]+ny*radius, p0[2]+nz*radius, nx, ny, nz, uFrac, 0)
		ring1[i] = m.addVertex(p1[0]+nx*radius, p1[1]+ny*radius, p1[2]+nz*radius, nx, ny, nz, uFrac, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	// Bottom cap (normal = -a).
	botCenter := m.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
	botRing := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		botRing[i] = m.addVertex(p0[0]+rx*radius, p0[1]+ry*radius, p0[2]+rz*radius, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		m.addTri(botCenter, botRing[next], botRing[i])
	}

	// Top cap (normal = +a).
	topCenter := m.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
	topRing := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		topRing[i] = m.addVertex(p1[0]+rx*radius, p1[1]+ry*radius, p1[2]+rz*radius, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		m.addTri(topCenter, topRing[i], topRing[next])
	}
}

func (m *mtnsSubmesh) addUVSphere(cx, cy, cz, radius float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	stride := slices + 1
	base := uint32(len(m.positions))
	for j := 0; j <= stacks; j++ {
		vFrac := float64(j) / float64(stacks)
		phi := math.Pi * vFrac
		sp := math.Sin(phi)
		cp := math.Cos(phi)
		for i := 0; i <= slices; i++ {
			uFrac := float64(i) / float64(slices)
			theta := 2.0 * math.Pi * uFrac
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			m.addVertex(cx+nx*radius, cy+ny*radius, cz+nz*radius, nx, ny, nz, uFrac, vFrac)
		}
	}
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			a := base + uint32(j*stride+i)
			b := base + uint32((j+1)*stride+i)
			c := base + uint32((j+1)*stride+i+1)
			d := base + uint32(j*stride+i+1)
			if j != 0 {
				m.addTri(a, d, b)
			}
			if j != stacks-1 {
				m.addTri(d, c, b)
			}
		}
	}
}

// mtnsRNG is a deterministic SplitMix64 PRNG.
type mtnsRNG struct {
	state uint64
}

func mtnsNewRNG(seed int64) *mtnsRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mtnsRNG{state: s}
}

func (r *mtnsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtnsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mtnsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtnsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtnsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mtnsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtennis-*.tmp")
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
