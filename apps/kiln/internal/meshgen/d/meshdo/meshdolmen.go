package meshdo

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
	mdlmDefaultStyle      = "portal"
	mdlmDefaultWidth      = 3.6
	mdlmDefaultDepth      = 3.0
	mdlmDefaultHeight     = 2.6
	mdlmDefaultCurbstones = 10
	mdlmDefaultSeed       = int64(1)
	mdlmMinCurbstones     = 0
	mdlmMaxCurbstones     = 24
)

var MeshdolmenCommand = &clikit.Command{
	Name:    "meshdolmen",
	Summary: "Generate procedural Neolithic portal dolmen, Stonehenge trilithon, and covered stone barrow GLBs",
	Define:  mdlmDefine,
}

type mdlmOptions struct {
	Style      string
	Width      float64
	Depth      float64
	Height     float64
	Moss       bool
	Lichen     bool
	Curbstones int
	Seed       int64
}

type mdlmReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Width      float64    `json:"width"`
	Depth      float64    `json:"depth"`
	Height     float64    `json:"height"`
	Moss       bool       `json:"moss"`
	Lichen     bool       `json:"lichen"`
	Curbstones int        `json:"curbstones"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mdlmResult struct {
	clikit.Result
	mdlmReport
}

func mdlmDefaultOptions() mdlmOptions {
	return mdlmOptions{
		Style:      mdlmDefaultStyle,
		Width:      mdlmDefaultWidth,
		Depth:      mdlmDefaultDepth,
		Height:     mdlmDefaultHeight,
		Moss:       true,
		Lichen:     true,
		Curbstones: mdlmDefaultCurbstones,
		Seed:       mdlmDefaultSeed,
	}
}

func mdlmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mdlmDefaultOptions()
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		height     float64
		moss       bool
		lichen     bool
		curbstones int
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "dolmen `style`: portal, trilithon, or barrow")
	fs.Float64Var(&width, "width", defaults.Width, "overall monument `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall monument `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall monument `height` in meters (> 0)")
	fs.BoolVar(&moss, "moss", defaults.Moss, "include mossy turf pads, crevice moss, and overgrowth")
	fs.BoolVar(&lichen, "lichen", defaults.Lichen, "include weathered lichen stone accents")
	fs.IntVar(&curbstones, "curbstones", defaults.Curbstones, "surrounding curb boulder or cobble ring `count` (0..24)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for rock weathering and boulder placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dolmen takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dolmen needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mdlmValidStyle(style) {
			return clikit.Usagef("-style must be portal, trilithon, or barrow, got %q", style)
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
		if curbstones < mdlmMinCurbstones || curbstones > mdlmMaxCurbstones {
			return clikit.Usagef("-curbstones must be in [%d, %d], got %d", mdlmMinCurbstones, mdlmMaxCurbstones, curbstones)
		}

		opts := mdlmOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			Height:     height,
			Moss:       moss,
			Lichen:     lichen,
			Curbstones: curbstones,
			Seed:       seed,
		}

		rep, err := mdlmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdlmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdolmen"},
			mdlmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, moss=%t, lichen=%t, curbstones=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Moss, rep.Lichen, rep.Curbstones, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdlmValidStyle(s string) bool {
	switch s {
	case "portal", "trilithon", "barrow":
		return true
	default:
		return false
	}
}

type mdlmBuilders struct {
	granite   *mdlmSubmesh
	sarsen    *mdlmSubmesh
	moss      *mdlmSubmesh
	lichen    *mdlmSubmesh
	darkstone *mdlmSubmesh
	bronze    *mdlmSubmesh
	ember     *mdlmSubmesh
}

func mdlmBuild(opts mdlmOptions) (*scenemodel.Built, mdlmReport, error) {
	if !mdlmValidStyle(opts.Style) {
		return nil, mdlmReport{}, fmt.Errorf("gen mesh dolmen: invalid style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width <= 0 {
		return nil, mdlmReport{}, fmt.Errorf("gen mesh dolmen: invalid width %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth <= 0 {
		return nil, mdlmReport{}, fmt.Errorf("gen mesh dolmen: invalid depth %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height <= 0 {
		return nil, mdlmReport{}, fmt.Errorf("gen mesh dolmen: invalid height %v", opts.Height)
	}
	if opts.Curbstones < mdlmMinCurbstones || opts.Curbstones > mdlmMaxCurbstones {
		return nil, mdlmReport{}, fmt.Errorf("gen mesh dolmen: invalid curbstones %d", opts.Curbstones)
	}

	b := &mdlmBuilders{
		granite:   &mdlmSubmesh{},
		sarsen:    &mdlmSubmesh{},
		moss:      &mdlmSubmesh{},
		lichen:    &mdlmSubmesh{},
		darkstone: &mdlmSubmesh{},
		bronze:    &mdlmSubmesh{},
		ember:     &mdlmSubmesh{},
	}
	rng := mdlmNewRNG(opts.Seed)

	switch opts.Style {
	case "portal":
		mdlmBuildPortal(b, opts, rng)
	case "trilithon":
		mdlmBuildTrilithon(b, opts, rng)
	case "barrow":
		mdlmBuildBarrow(b, opts, rng)
	}

	// Ground cleanly on y = 0 and scale proportionally from canonical size.
	allSubs := []*mdlmSubmesh{b.granite, b.sarsen, b.moss, b.lichen, b.darkstone, b.bronze, b.ember}
	minY := math.Inf(1)
	for _, s := range allSubs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}

	sx := opts.Width / mdlmDefaultWidth
	sy := opts.Height / mdlmDefaultHeight
	sz := opts.Depth / mdlmDefaultDepth
	invSX := 1.0 / sx
	invSY := 1.0 / sy
	invSZ := 1.0 / sz

	if !math.IsInf(minY, 0) {
		shiftY := -minY
		for _, s := range allSubs {
			for i := range s.positions {
				s.positions[i].X = float32(float64(s.positions[i].X) * sx)
				s.positions[i].Y = float32((float64(s.positions[i].Y) + shiftY) * sy)
				s.positions[i].Z = float32(float64(s.positions[i].Z) * sz)

				nx := float64(s.normals[i].X) * invSX
				ny := float64(s.normals[i].Y) * invSY
				nz := float64(s.normals[i].Z) * invSZ
				nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if nl > 1e-12 {
					s.normals[i] = math3d.Vec3{
						X: float32(nx / nl),
						Y: float32(ny / nl),
						Z: float32(nz / nl),
					}
				} else {
					s.normals[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
				}
			}
		}
	}

	graniteRGB := mdlmSRGB3(0.46, 0.45, 0.43)
	sarsenRGB := mdlmSRGB3(0.67, 0.60, 0.48)
	mossRGB := mdlmSRGB3(0.21, 0.36, 0.16)
	lichenRGB := mdlmSRGB3(0.58, 0.63, 0.43)
	darkstoneRGB := mdlmSRGB3(0.11, 0.11, 0.12)
	bronzeRGB := mdlmSRGB3(0.56, 0.43, 0.24)
	emberRGB := mdlmSRGB3(1.00, 0.56, 0.16)

	type mdlmSlot struct {
		sub *mdlmSubmesh
		mat scenemodel.Material
	}
	slots := []mdlmSlot{
		{
			sub: b.granite,
			mat: scenemodel.Material{
				Name:      "dolmen_granite",
				BaseColor: math3d.Vec4{X: float32(graniteRGB[0]), Y: float32(graniteRGB[1]), Z: float32(graniteRGB[2]), W: 1},
				Roughness: 0.88,
				Metallic:  0.03,
			},
		},
		{
			sub: b.sarsen,
			mat: scenemodel.Material{
				Name:      "dolmen_sarsen",
				BaseColor: math3d.Vec4{X: float32(sarsenRGB[0]), Y: float32(sarsenRGB[1]), Z: float32(sarsenRGB[2]), W: 1},
				Roughness: 0.84,
				Metallic:  0.02,
			},
		},
		{
			sub: b.moss,
			mat: scenemodel.Material{
				Name:      "dolmen_moss",
				BaseColor: math3d.Vec4{X: float32(mossRGB[0]), Y: float32(mossRGB[1]), Z: float32(mossRGB[2]), W: 1},
				Roughness: 0.95,
				Metallic:  0.0,
			},
		},
		{
			sub: b.lichen,
			mat: scenemodel.Material{
				Name:      "dolmen_lichen",
				BaseColor: math3d.Vec4{X: float32(lichenRGB[0]), Y: float32(lichenRGB[1]), Z: float32(lichenRGB[2]), W: 1},
				Roughness: 0.90,
				Metallic:  0.0,
			},
		},
		{
			sub: b.darkstone,
			mat: scenemodel.Material{
				Name:      "dolmen_darkstone",
				BaseColor: math3d.Vec4{X: float32(darkstoneRGB[0]), Y: float32(darkstoneRGB[1]), Z: float32(darkstoneRGB[2]), W: 1},
				Roughness: 0.94,
				Metallic:  0.02,
			},
		},
		{
			sub: b.bronze,
			mat: scenemodel.Material{
				Name:      "dolmen_bronze",
				BaseColor: math3d.Vec4{X: float32(bronzeRGB[0]), Y: float32(bronzeRGB[1]), Z: float32(bronzeRGB[2]), W: 1},
				Roughness: 0.42,
				Metallic:  0.78,
			},
		},
		{
			sub: b.ember,
			mat: scenemodel.Material{
				Name:      "dolmen_ember",
				BaseColor: math3d.Vec4{X: float32(emberRGB[0]), Y: float32(emberRGB[1]), Z: float32(emberRGB[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(emberRGB[0]) * 2.6,
					Y: float32(emberRGB[1]) * 2.2,
					Z: float32(emberRGB[2]) * 1.4,
				},
				Roughness: 0.25,
				Metallic:  0.05,
			},
		},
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
	node := scene3d.NewNode("dolmen")
	if err := root.AddChild(node); err != nil {
		return nil, mdlmReport{}, fmt.Errorf("gen mesh dolmen: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dolmen": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dolmen",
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

	rep := mdlmReport{
		Style:      opts.Style,
		Width:      opts.Width,
		Depth:      opts.Depth,
		Height:     opts.Height,
		Moss:       opts.Moss,
		Lichen:     opts.Lichen,
		Curbstones: opts.Curbstones,
		Seed:       opts.Seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mdlmCleanVec3(bMin),
		BoundsMax:  mdlmCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdlmWriteGLB(outPath string, opts mdlmOptions) (mdlmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdlmReport{}, errors.New("gen mesh dolmen: output path is required")
	}

	built, rep, err := mdlmBuild(opts)
	if err != nil {
		return mdlmReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdlmReport{}, fmt.Errorf("gen mesh dolmen: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdlmReport{}, fmt.Errorf("gen mesh dolmen: mkdir: %w", err)
	}
	if err := mdlmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdlmReport{}, fmt.Errorf("gen mesh dolmen: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Portal Dolmen (Poulnabrone-style Neolithic megalithic tomb)
// -----------------------------------------------------------------------------

func mdlmBuildPortal(b *mdlmBuilders, opts mdlmOptions, rng *mdlmRNG) {
	// Low irregular cairn turf bed & flagstone apron.
	if opts.Moss {
		mdlmAddMossPad(b.moss, 0, 0.08, 0.0, 1.75, 0.14, 1.48, 0, 0, rng)
	}
	// Recessed flagstone floor slabs inside the chamber.
	for i := 0; i < 4; i++ {
		fx := -0.45 + float64(i%2)*0.90 + (rng.float64()-0.5)*0.12
		fz := -0.35 + float64(i/2)*0.72 + (rng.float64()-0.5)*0.12
		mdlmAddBeveledSlab(b.granite, [3]float64{fx, 0.08, fz}, 0.78, 0.12, 0.62, 0.04, 0, 0, (rng.float64()-0.5)*0.25, 0.02, rng)
	}

	// Four rough-hewn granite orthostat uprights:
	// Two tall front portal stones (+Z) and two shorter rear support stones (-Z).
	orthostats := []struct {
		x, z       float64
		w, d, h    float64
		leanX      float64
		leanZ      float64
		yaw        float64
		taperTop   float64
		creviceTop bool
	}{
		// Front-left tall portal stone
		{-0.82, 0.42, 0.34, 0.68, 1.88, 0.07, -0.08, 0.12, 0.76, true},
		// Front-right tall portal stone
		{0.84, 0.40, 0.36, 0.70, 1.86, -0.06, -0.07, -0.10, 0.78, true},
		// Rear-left shorter support orthostat
		{-0.64, -0.78, 0.32, 0.56, 1.38, 0.09, 0.06, -0.18, 0.74, true},
		// Rear-right shorter support orthostat
		{0.62, -0.74, 0.34, 0.54, 1.34, -0.08, 0.07, 0.16, 0.75, true},
	}

	for _, o := range orthostats {
		mdlmAddOrthostat(b.granite, o.x, 0.06, o.z, o.w, o.d, o.h, o.leanX, o.leanZ, o.yaw, o.taperTop, 0.032, rng)
		// Crevice shadow wedge and moss cushion at orthostat top.
		topX := o.x + o.leanX*o.h
		topZ := o.z + o.leanZ*o.h
		mdlmAddRock(b.darkstone, topX, o.h+0.02, topZ, o.w*0.42, 0.06, o.d*0.36, rng)
		if opts.Moss && o.creviceTop {
			mdlmAddMossPad(b.moss, topX, o.h+0.04, topZ, o.w*0.62, 0.07, o.d*0.52, 0, 0, rng)
			mdlmAddMossPad(b.moss, o.x*1.04, 0.14, o.z*1.02, o.w*0.92, 0.09, o.d*0.68, 0, 0, rng)
		}
		if opts.Lichen {
			// Crustose lichen patches clinging to outer orthostat flanks.
			sideSign := 1.0
			if o.x < 0 {
				sideSign = -1.0
			}
			mdlmAddLichenPatch(b.lichen,
				[3]float64{o.x + sideSign*(o.w*0.52), o.h * 0.54, o.z + 0.04},
				[3]float64{sideSign, 0.05, 0.08},
				[3]float64{0, 0, 1},
				0.22, 0.18, 0.022, rng)
		}
	}

	// Low dressed sarsen sill / portal blocking stone between front orthostats.
	mdlmAddBeveledSlab(b.sarsen, [3]float64{0.0, 0.34, 0.42}, 1.18, 0.52, 0.24, 0.04, 0.04, 0.0, 0.02, 0.015, rng)

	// Massive inclined overhanging flat capstone slab resting on the orthostats.
	// Slopes down toward the rear (-Z) at ~15 degrees, overhanging generously in front.
	capPitch := -0.26 // radians: front (+Z) higher, rear (-Z) lower
	capCenter := [3]float64{0.02, 1.88, -0.06}
	mdlmAddCapstoneSlab(b.granite, capCenter, 3.05, 0.42, 2.55, capPitch, 0.02, 0.04, 0.055, rng)

	// Moss pads and lichen accents across the weathered top of the capstone.
	if opts.Moss {
		mdlmAddMossPad(b.moss, -0.58, 2.18, 0.42, 0.48, 0.07, 0.36, capPitch, 0.03, rng)
		mdlmAddMossPad(b.moss, 0.62, 1.96, -0.44, 0.56, 0.08, 0.42, capPitch, -0.02, rng)
		mdlmAddMossPad(b.moss, 0.04, 1.76, -1.05, 0.62, 0.07, 0.32, capPitch, 0.01, rng)
	}
	if opts.Lichen {
		capNormal := [3]float64{0.0, math.Cos(capPitch), math.Sin(capPitch)}
		mdlmAddLichenPatch(b.lichen, [3]float64{0.48, 2.18, 0.35}, capNormal, [3]float64{1, 0, 0}, 0.44, 0.34, 0.02, rng)
		mdlmAddLichenPatch(b.lichen, [3]float64{-0.76, 1.97, -0.38}, capNormal, [3]float64{1, 0, 0}, 0.38, 0.30, 0.02, rng)
		mdlmAddLichenPatch(b.lichen, [3]float64{0.10, 2.24, 0.72}, capNormal, [3]float64{1, 0, 0}, 0.32, 0.24, 0.018, rng)
	}

	// Faint carved Neolithic spiral petroglyphs on the front sill stone and left portal stone.
	mdlmAddSpiralPetroglyph(b.darkstone, b.bronze,
		[3]float64{-0.22, 0.38, 0.55},
		[3]float64{0, 0, 1},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		0.14, 2.4)
	mdlmAddSpiralPetroglyph(b.darkstone, b.bronze,
		[3]float64{0.20, 0.36, 0.55},
		[3]float64{0, 0, 1},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		0.12, 2.1)

	// Scattered curb boulders around the perimeter.
	for i := 0; i < opts.Curbstones; i++ {
		ang := (float64(i)/float64(max(opts.Curbstones, 1)))*2*math.Pi + (rng.float64()-0.5)*0.26
		radX := 1.48 + rng.float64()*0.32
		radZ := 1.24 + rng.float64()*0.26
		bx := math.Cos(ang) * radX
		bz := math.Sin(ang) * radZ
		rx := 0.20 + rng.float64()*0.14
		ry := 0.13 + rng.float64()*0.11
		rz := 0.18 + rng.float64()*0.13
		mdlmAddRock(b.granite, bx, ry*0.62, bz, rx, ry, rz, rng)
		if opts.Moss && i%2 == 0 {
			mdlmAddMossPad(b.moss, bx, ry*1.16, bz, rx*0.76, 0.045, rz*0.74, 0, 0, rng)
		}
		if opts.Lichen && i%3 == 1 {
			mdlmAddLichenPatch(b.lichen, [3]float64{bx, ry*1.12 + 0.01, bz}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, rx*0.55, rz*0.50, 0.016, rng)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Trilithon (Stonehenge-style dressed sarsen uprights & lintel)
// -----------------------------------------------------------------------------

func mdlmBuildTrilithon(b *mdlmBuilders, opts mdlmOptions, rng *mdlmRNG) {
	// Surrounding turf-and-cobble ring platform.
	if opts.Moss {
		mdlmAddTurfRing(b.moss, 0, 0.0, 0, 1.15, 1.72, 0.16, 20, rng)
	}
	// Central cobble paving apron inside the turf ring.
	mdlmAddBeveledSlab(b.granite, [3]float64{0, 0.06, 0}, 2.45, 0.12, 1.68, 0.06, 0, 0, 0, 0.02, rng)

	// Twin monumental dressed sarsen sandstone uprights.
	pillarOffsetX := 0.78
	pillarH := 2.02
	for _, sign := range []float64{-1.0, 1.0} {
		px := sign * pillarOffsetX
		leanX := -sign * 0.018 // subtle inward ceremonial batter
		mdlmAddDressedMonolith(b.sarsen, px, 0.08, 0.0, 0.74, 0.56, pillarH, leanX, 0.0, 0.04, 0.012, rng)

		// Carved hemispherical/cylindrical tenon boss on top of each monolith.
		tenonX := px + leanX*pillarH
		tenonProfile := [][2]float64{
			{0.14, 0.00},
			{0.13, 0.06},
			{0.10, 0.11},
			{0.05, 0.14},
			{0.00, 0.15},
		}
		mdlmAddLathe(b.sarsen, tenonX, 0.08+pillarH-0.02, 0.0, tenonProfile, 10, 1.0)
		// Dark shadow mortise collar reveal where lintel meets upright.
		mdlmAddBeveledSlab(b.darkstone, [3]float64{tenonX, 0.08 + pillarH + 0.01, 0.0}, 0.62, 0.03, 0.46, 0.01, 0, 0, 0, 0.004, rng)

		// Base moss collar and windward lichen patches.
		if opts.Moss {
			mdlmAddMossPad(b.moss, px, 0.14, 0.0, 0.52, 0.08, 0.42, 0, 0, rng)
			mdlmAddMossPad(b.moss, tenonX, 0.08+pillarH+0.02, 0.24, 0.22, 0.04, 0.12, 0, 0, rng)
		}
		if opts.Lichen {
			mdlmAddLichenPatch(b.lichen,
				[3]float64{px, 1.15, 0.29},
				[3]float64{0, 0.04, 1},
				[3]float64{1, 0, 0},
				0.24, 0.34, 0.018, rng)
			mdlmAddLichenPatch(b.lichen,
				[3]float64{px + sign*0.36, 1.48, -0.02},
				[3]float64{sign, 0.04, 0},
				[3]float64{0, 0, 1},
				0.20, 0.28, 0.018, rng)
		}
	}

	// Monumental dressed horizontal sarsen lintel beam spanning both uprights.
	lintelY := 0.08 + pillarH + 0.26
	mdlmAddBeveledSlab(b.sarsen, [3]float64{0.0, lintelY, 0.0}, 2.74, 0.48, 0.72, 0.06, 0.0, 0.0, 0.0, 0.018, rng)

	// Moss & lichen weathering along the top of the lintel.
	if opts.Moss {
		mdlmAddMossPad(b.moss, -0.68, lintelY+0.25, 0.04, 0.42, 0.06, 0.26, 0, 0, rng)
		mdlmAddMossPad(b.moss, 0.72, lintelY+0.25, -0.05, 0.38, 0.055, 0.24, 0, 0, rng)
	}
	if opts.Lichen {
		mdlmAddLichenPatch(b.lichen, [3]float64{0.05, lintelY + 0.245, 0.02}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, 0.56, 0.26, 0.018, rng)
		mdlmAddLichenPatch(b.lichen, [3]float64{-0.35, lintelY + 0.02, 0.37}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, 0.34, 0.15, 0.016, rng)
	}

	// Recumbent bluestone/granite altar slab centered beneath the trilithon arch.
	mdlmAddBeveledSlab(b.granite, [3]float64{0.0, 0.24, 0.16}, 1.04, 0.24, 0.58, 0.04, 0, 0, 0.02, 0.012, rng)
	// Carved bronze ceremonial sun-disc plaque set onto the altar slab.
	plaqueProfile := [][2]float64{
		{0.18, 0.00},
		{0.17, 0.025},
		{0.12, 0.032},
		{0.09, 0.022},
		{0.00, 0.028},
	}
	mdlmAddLathe(b.bronze, 0.0, 0.36, 0.16, plaqueProfile, 12, 1.0)

	// Cobble / sarsen ring stones set around the turf perimeter.
	for i := 0; i < opts.Curbstones; i++ {
		ang := (float64(i) / float64(max(opts.Curbstones, 1))) * 2 * math.Pi
		radX := 1.48 + (rng.float64()-0.5)*0.12
		radZ := 1.22 + (rng.float64()-0.5)*0.12
		bx := math.Cos(ang) * radX
		bz := math.Sin(ang) * radZ
		rx := 0.16 + rng.float64()*0.10
		ry := 0.11 + rng.float64()*0.08
		rz := 0.15 + rng.float64()*0.09
		target := b.granite
		if i%3 == 0 {
			target = b.sarsen
		}
		mdlmAddRock(target, bx, ry*0.72, bz, rx, ry, rz, rng)
		if opts.Lichen && i%2 == 0 {
			mdlmAddLichenPatch(b.lichen, [3]float64{bx, ry*1.28 + 0.01, bz}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, rx*0.52, rz*0.48, 0.014, rng)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Barrow (Covered passage-tomb dolmen mound with offering bowl)
// -----------------------------------------------------------------------------

func mdlmBuildBarrow(b *mdlmBuilders, opts mdlmOptions, rng *mdlmRNG) {
	// Domed earth-and-moss turf mound covering the rear and sides of the passage tomb.
	moundTarget := b.moss
	if !opts.Moss {
		moundTarget = b.granite
	}
	mdlmAddBarrowMound(moundTarget, 0.0, 0.0, -0.22, 1.72, 2.08, 1.32, rng)

	// Recessed dark tomb passage interior (backplate, inner walls, ceiling) creating a deep shadowed portal.
	mdlmAddBoxTransformed(b.darkstone, [3]float64{0.0, 0.66, -0.18}, [3]float64{0.46, 0.62, 0.08}, [3]float64{}, 1.0)
	mdlmAddBoxTransformed(b.darkstone, [3]float64{-0.46, 0.66, 0.24}, [3]float64{0.06, 0.62, 0.44}, [3]float64{}, 1.0)
	mdlmAddBoxTransformed(b.darkstone, [3]float64{0.46, 0.66, 0.24}, [3]float64{0.06, 0.62, 0.44}, [3]float64{}, 1.0)
	mdlmAddBoxTransformed(b.darkstone, [3]float64{0.0, 1.24, 0.24}, [3]float64{0.50, 0.06, 0.44}, [3]float64{}, 1.0)

	// Dressed sarsen threshold sill and inner passage jambs.
	mdlmAddBeveledSlab(b.sarsen, [3]float64{0.0, 0.08, 0.66}, 1.38, 0.16, 0.56, 0.03, 0, 0, 0, 0.01, rng)
	mdlmAddDressedMonolith(b.sarsen, -0.52, 0.10, 0.52, 0.24, 0.34, 1.26, 0.02, 0, 0.03, 0.01, rng)
	mdlmAddDressedMonolith(b.sarsen, 0.52, 0.10, 0.52, 0.24, 0.34, 1.26, -0.02, 0, -0.03, 0.01, rng)

	// Flanking rough-hewn granite entry megaliths framing the tomb portal.
	mdlmAddOrthostat(b.granite, -0.78, 0.04, 0.72, 0.38, 0.48, 1.44, 0.05, -0.04, 0.24, 0.78, 0.028, rng)
	mdlmAddOrthostat(b.granite, 0.78, 0.04, 0.72, 0.38, 0.48, 1.44, -0.05, -0.04, -0.24, 0.78, 0.028, rng)

	// Outward-flaring forecourt wing stones.
	mdlmAddOrthostat(b.granite, -1.22, 0.02, 0.88, 0.34, 0.42, 0.92, 0.04, 0.0, 0.52, 0.80, 0.026, rng)
	mdlmAddOrthostat(b.granite, 1.22, 0.02, 0.88, 0.34, 0.42, 0.92, -0.04, 0.0, -0.52, 0.80, 0.026, rng)

	// Heavy granite portal lintel slab protruding from the brow of the turf barrow.
	mdlmAddCapstoneSlab(b.granite, [3]float64{0.0, 1.54, 0.64}, 2.08, 0.36, 0.96, -0.05, 0.0, 0.0, 0.035, rng)

	// Overhanging moss lip and lichen accents on the portal megaliths.
	if opts.Moss {
		mdlmAddMossPad(b.moss, 0.0, 1.76, 0.64, 0.86, 0.10, 0.42, -0.05, 0, rng)
		mdlmAddMossPad(b.moss, -0.82, 0.16, 0.88, 0.36, 0.08, 0.28, 0, 0, rng)
		mdlmAddMossPad(b.moss, 0.82, 0.16, 0.88, 0.36, 0.08, 0.28, 0, 0, rng)
	}
	if opts.Lichen {
		mdlmAddLichenPatch(b.lichen, [3]float64{-0.76, 0.84, 0.98}, [3]float64{-0.22, 0.05, 0.97}, [3]float64{1, 0, 0}, 0.22, 0.26, 0.018, rng)
		mdlmAddLichenPatch(b.lichen, [3]float64{0.76, 0.88, 0.98}, [3]float64{0.22, 0.05, 0.97}, [3]float64{1, 0, 0}, 0.22, 0.24, 0.018, rng)
		mdlmAddLichenPatch(b.lichen, [3]float64{0.18, 1.56, 1.12}, [3]float64{0, 0.06, 1}, [3]float64{1, 0, 0}, 0.32, 0.14, 0.016, rng)
	}

	// Ceremonial bronze offering bowl on a carved sarsen plinth in the forecourt (+Z).
	bowlZ := 1.18
	mdlmAddBeveledSlab(b.sarsen, [3]float64{0.0, 0.14, bowlZ}, 0.56, 0.28, 0.56, 0.04, 0, 0, math.Pi/4, 0.01, rng)
	bowlProfile := [][2]float64{
		{0.15, 0.00},
		{0.13, 0.04},
		{0.08, 0.10},
		{0.11, 0.15},
		{0.22, 0.22},
		{0.24, 0.29},
		{0.21, 0.30},
		{0.18, 0.23},
		{0.08, 0.18},
		{0.00, 0.17},
	}
	mdlmAddLathe(b.bronze, 0.0, 0.28, bowlZ, bowlProfile, 14, 1.2)

	// Glowing coal bed & multi-tongue flickering flame inside the offering bowl.
	mdlmAddMossPad(b.ember, 0.0, 0.51, bowlZ, 0.16, 0.05, 0.16, 0, 0, rng)
	mdlmAddFlameTongue(b.ember, 0.0, 0.53, bowlZ, 0.085, 0.26, 0.015, -0.01, rng)
	mdlmAddFlameTongue(b.ember, -0.05, 0.52, bowlZ+0.03, 0.055, 0.18, -0.025, 0.02, rng)
	mdlmAddFlameTongue(b.ember, 0.055, 0.52, bowlZ-0.02, 0.050, 0.16, 0.022, -0.02, rng)

	// Retaining kerbstone ring around the rear and flanks of the barrow mound (leaving the +Z forecourt open).
	if opts.Curbstones > 0 {
		startAng := math.Pi * 0.28
		endAng := math.Pi * 1.72
		for i := 0; i < opts.Curbstones; i++ {
			t := 0.5
			if opts.Curbstones > 1 {
				t = float64(i) / float64(opts.Curbstones-1)
			}
			// Distribute around the back arc (from +X around -Z to -X).
			ang := startAng + t*(endAng-startAng) + math.Pi*0.5
			radX := 1.66 + (rng.float64()-0.5)*0.08
			radZ := 1.24 + (rng.float64()-0.5)*0.08
			bx := math.Cos(ang) * radX
			bz := -0.22 + math.Sin(ang)*radZ
			rx := 0.22 + rng.float64()*0.10
			ry := 0.24 + rng.float64()*0.12
			rz := 0.18 + rng.float64()*0.09
			mdlmAddRock(b.granite, bx, ry*0.66, bz, rx, ry, rz, rng)
			if opts.Moss && i%2 == 0 {
				mdlmAddMossPad(b.moss, bx, ry*1.20, bz, rx*0.72, 0.05, rz*0.70, 0, 0, rng)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Procedural megalithic geometry builders
// -----------------------------------------------------------------------------

func mdlmAddOrthostat(s *mdlmSubmesh, cx, baseY, cz, w, d, h, leanX, leanZ, yaw, taperTop, jitter float64, rng *mdlmRNG) {
	levels := []struct {
		t, sx, sz float64
	}{
		{0.00, 1.06, 1.06},
		{0.25, 1.00, 1.02},
		{0.55, 0.94, 0.96},
		{0.82, taperTop + 0.08, taperTop + 0.06},
		{1.00, taperTop, taperTop * 0.92},
	}
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	rings := make([][][3]float64, len(levels))
	for li, lv := range levels {
		hw := (w * 0.5) * lv.sx
		hd := (d * 0.5) * lv.sz
		cxOct := hw * 0.72
		czOct := hd * 0.72
		pts := [][2]float64{
			{cxOct, hd},
			{-cxOct, hd},
			{-hw, czOct},
			{-hw, -czOct},
			{-cxOct, -hd},
			{cxOct, -hd},
			{hw, -czOct},
			{hw, czOct},
		}
		ring := make([][3]float64, len(pts))
		y := baseY + lv.t*h
		ox := cx + leanX*lv.t*h
		oz := cz + leanZ*lv.t*h
		for pi, pt := range pts {
			lx := pt[0] + (rng.float64()-0.5)*jitter*2
			lz := pt[1] + (rng.float64()-0.5)*jitter*2
			ly := y
			if li > 0 && li < len(levels)-1 {
				ly += (rng.float64() - 0.5) * jitter
			}
			rx := lx*cosY - lz*sinY
			rz := lx*sinY + lz*cosY
			ring[pi] = [3]float64{ox + rx, ly, oz + rz}
		}
		rings[li] = ring
	}
	mdlmAddLoftedRings(s, rings, true, true, 0.7)
}

func mdlmAddDressedMonolith(s *mdlmSubmesh, cx, baseY, cz, w, d, h, leanX, leanZ, bevel, jitter float64, rng *mdlmRNG) {
	levels := []struct {
		t, scale float64
	}{
		{0.00, 1.03},
		{0.20, 1.00},
		{0.50, 0.97},
		{0.82, 0.93},
		{0.96, 0.90},
		{1.00, 0.86},
	}
	rings := make([][][3]float64, len(levels))
	for li, lv := range levels {
		hw := (w * 0.5) * lv.scale
		hd := (d * 0.5) * lv.scale
		bv := math.Min(bevel, math.Min(hw, hd)*0.35)
		pts := [][2]float64{
			{hw - bv, hd},
			{-hw + bv, hd},
			{-hw, hd - bv},
			{-hw, -hd + bv},
			{-hw + bv, -hd},
			{hw - bv, -hd},
			{hw, -hd + bv},
			{hw, hd - bv},
		}
		ring := make([][3]float64, len(pts))
		y := baseY + lv.t*h
		ox := cx + leanX*lv.t*h
		oz := cz + leanZ*lv.t*h
		for pi, pt := range pts {
			jx := (rng.float64() - 0.5) * jitter
			jz := (rng.float64() - 0.5) * jitter
			ring[pi] = [3]float64{ox + pt[0] + jx, y, oz + pt[1] + jz}
		}
		rings[li] = ring
	}
	mdlmAddLoftedRings(s, rings, true, true, 0.6)
}

func mdlmAddCapstoneSlab(s *mdlmSubmesh, center [3]float64, w, h, d, pitchX, rollZ, yawY, jitter float64, rng *mdlmRNG) {
	const sides = 12
	// Precompute irregular radial profile for an authentic rough-hewn megalithic slab.
	radScale := make([]float64, sides)
	for i := 0; i < sides; i++ {
		ang := (float64(i) / float64(sides)) * 2 * math.Pi
		// Slightly broader toward front (+Z), tapered toward rear (-Z) like Poulnabrone.
		frontBias := 1.0 + 0.08*math.Sin(ang)
		radScale[i] = frontBias * (0.90 + rng.float64()*0.18)
	}

	layerSpecs := []struct {
		yFrac, rFrac float64
	}{
		{-0.50, 0.88},
		{-0.18, 1.00},
		{0.20, 0.99},
		{0.50, 0.86},
	}

	rings := make([][][3]float64, len(layerSpecs))
	for li, ls := range layerSpecs {
		ring := make([][3]float64, sides)
		for i := 0; i < sides; i++ {
			ang := (float64(i) / float64(sides)) * 2 * math.Pi
			rx := (w * 0.5) * radScale[i] * ls.rFrac
			rz := (d * 0.5) * radScale[i] * ls.rFrac
			lx := math.Cos(ang)*rx + (rng.float64()-0.5)*jitter
			lz := math.Sin(ang)*rz + (rng.float64()-0.5)*jitter
			ly := ls.yFrac*h + (rng.float64()-0.5)*jitter*0.65
			p := mdlmRotateXYZ([3]float64{lx, ly, lz}, pitchX, yawY, rollZ)
			ring[i] = [3]float64{center[0] + p[0], center[1] + p[1], center[2] + p[2]}
		}
		rings[li] = ring
	}
	mdlmAddLoftedRings(s, rings, true, true, 0.55)
}

func mdlmAddBeveledSlab(s *mdlmSubmesh, center [3]float64, w, h, d, bevel, pitchX, rollZ, yawY, jitter float64, rng *mdlmRNG) {
	hw, hh, hd := w*0.5, h*0.5, d*0.5
	bv := math.Min(bevel, math.Min(hw, math.Min(hh, hd))*0.45)
	layerSpecs := []struct {
		y, inset float64
	}{
		{-hh, bv * 0.6},
		{-hh + bv, 0},
		{hh - bv, 0},
		{hh, bv * 0.7},
	}
	rings := make([][][3]float64, len(layerSpecs))
	for li, ls := range layerSpecs {
		ew := hw - ls.inset
		ed := hd - ls.inset
		cb := math.Min(bv, math.Min(ew, ed)*0.45)
		pts := [][2]float64{
			{ew - cb, ed},
			{-ew + cb, ed},
			{-ew, ed - cb},
			{-ew, -ed + cb},
			{-ew + cb, -ed},
			{ew - cb, -ed},
			{ew, -ed + cb},
			{ew, ed - cb},
		}
		ring := make([][3]float64, len(pts))
		for pi, pt := range pts {
			lx := pt[0] + (rng.float64()-0.5)*jitter
			ly := ls.y + (rng.float64()-0.5)*jitter*0.4
			lz := pt[1] + (rng.float64()-0.5)*jitter
			p := mdlmRotateXYZ([3]float64{lx, ly, lz}, pitchX, yawY, rollZ)
			ring[pi] = [3]float64{center[0] + p[0], center[1] + p[1], center[2] + p[2]}
		}
		rings[li] = ring
	}
	mdlmAddLoftedRings(s, rings, true, true, 0.65)
}

func mdlmAddTurfRing(s *mdlmSubmesh, cx, baseY, cz, innerR, outerR, height float64, segs int, rng *mdlmRNG) {
	if segs < 8 {
		segs = 8
	}
	midR := (innerR + outerR) * 0.5
	for i := 0; i < segs; i++ {
		a0 := (float64(i) / float64(segs)) * 2 * math.Pi
		a1 := (float64(i+1) / float64(segs)) * 2 * math.Pi
		h0 := height * (0.88 + 0.22*math.Sin(a0*3+0.4))
		h1 := height * (0.88 + 0.22*math.Sin(a1*3+0.4))
		aspectZ := 0.84

		in0 := [3]float64{cx + math.Cos(a0)*innerR, baseY, cz + math.Sin(a0)*innerR*aspectZ}
		in1 := [3]float64{cx + math.Cos(a1)*innerR, baseY, cz + math.Sin(a1)*innerR*aspectZ}
		top0 := [3]float64{cx + math.Cos(a0)*midR, baseY + h0, cz + math.Sin(a0)*midR*aspectZ}
		top1 := [3]float64{cx + math.Cos(a1)*midR, baseY + h1, cz + math.Sin(a1)*midR*aspectZ}
		out0 := [3]float64{cx + math.Cos(a0)*outerR, baseY, cz + math.Sin(a0)*outerR*aspectZ}
		out1 := [3]float64{cx + math.Cos(a1)*outerR, baseY, cz + math.Sin(a1)*outerR*aspectZ}

		// Inner slope, outer slope, and bottom closure.
		mdlmAddQuad(s, in0, in1, top1, top0, 0.8)
		mdlmAddQuad(s, top0, top1, out1, out0, 0.8)
		mdlmAddQuad(s, out0, out1, in1, in0, 0.8)
	}
	_ = rng
}

func mdlmAddBarrowMound(s *mdlmSubmesh, cx, baseY, cz, rx, h, rz float64, rng *mdlmRNG) {
	const (
		radialSegs = 20
		latRings   = 6
	)
	rings := make([][][3]float64, latRings)
	for ri := 0; ri < latRings; ri++ {
		t := float64(ri) / float64(latRings-1) // 0 at base, 1 near crown
		elev := math.Sin(t * math.Pi * 0.5)
		radF := math.Cos(t * math.Pi * 0.46)
		ring := make([][3]float64, radialSegs)
		for si := 0; si < radialSegs; si++ {
			ang := (float64(si) / float64(radialSegs)) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Flatten the front (+Z) face smoothly where the passage portal opens.
			frontCut := 1.0
			if sa > 0.25 && t < 0.72 {
				frontCut = 1.0 - 0.36*(sa-0.25)*(1.0-t*0.75)
			}
			wobble := 1.0 + 0.04*math.Sin(ang*3+t*2) + (rng.float64()-0.5)*0.025
			px := cx + ca*rx*radF*wobble
			pz := cz + sa*rz*radF*frontCut*wobble
			py := baseY + elev*h
			if ri == 0 {
				py = baseY
			}
			ring[si] = [3]float64{px, py, pz}
		}
		rings[ri] = ring
	}
	mdlmAddLoftedRings(s, rings, true, true, 0.45)
}

func mdlmAddRock(s *mdlmSubmesh, cx, cy, cz, rx, ry, rz float64, rng *mdlmRNG) {
	const segs = 7
	latT := []float64{-0.82, -0.25, 0.35, 0.85}
	rings := make([][][3]float64, len(latT))
	for li, lt := range latT {
		rFac := math.Sqrt(math.Max(0.08, 1.0-lt*lt))
		ring := make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := (float64(i)/float64(segs))*2*math.Pi + float64(li)*0.22
			n := 0.82 + rng.float64()*0.34
			px := cx + math.Cos(ang)*rx*rFac*n
			pz := cz + math.Sin(ang)*rz*rFac*n
			py := cy + lt*ry*(0.88+rng.float64()*0.20)
			if li == 0 {
				py = math.Max(0, cy-ry*0.62)
			}
			ring[i] = [3]float64{px, py, pz}
		}
		rings[li] = ring
	}
	mdlmAddLoftedRings(s, rings, true, true, 1.2)
}

func mdlmAddMossPad(s *mdlmSubmesh, cx, cy, cz, rx, ry, rz, pitchX, rollZ float64, rng *mdlmRNG) {
	const segs = 9
	latSpecs := []struct {
		y, r float64
	}{
		{-0.35, 0.94},
		{0.15, 1.00},
		{0.68, 0.72},
		{1.00, 0.28},
	}
	rings := make([][][3]float64, len(latSpecs))
	for li, ls := range latSpecs {
		ring := make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := (float64(i) / float64(segs)) * 2 * math.Pi
			wob := 0.86 + rng.float64()*0.26
			lx := math.Cos(ang) * rx * ls.r * wob
			lz := math.Sin(ang) * rz * ls.r * wob
			ly := ls.y * ry
			p := mdlmRotateXYZ([3]float64{lx, ly, lz}, pitchX, 0, rollZ)
			ring[i] = [3]float64{cx + p[0], cy + p[1], cz + p[2]}
		}
		rings[li] = ring
	}
	mdlmAddLoftedRings(s, rings, true, true, 1.4)
}

func mdlmAddLichenPatch(s *mdlmSubmesh, center, normal, tangent [3]float64, rx, rz, thickness float64, rng *mdlmRNG) {
	n := mdlmNorm3(normal)
	t := mdlmNorm3(mdlmSub3(tangent, mdlmScale3(n, mdlmDot3(tangent, n))))
	if mdlmLen3(t) < 1e-6 {
		t = [3]float64{1, 0, 0}
	}
	b := mdlmNorm3(mdlmCross3(n, t))

	const segs = 8
	bot := make([][3]float64, segs)
	top := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := (float64(i) / float64(segs)) * 2 * math.Pi
		wob := 0.76 + rng.float64()*0.44
		u := math.Cos(ang) * rx * wob
		v := math.Sin(ang) * rz * wob
		offset := mdlmAdd3(mdlmScale3(t, u), mdlmScale3(b, v))
		bot[i] = mdlmAdd3(center, offset)
		top[i] = mdlmAdd3(mdlmAdd3(center, mdlmScale3(offset, 0.82)), mdlmScale3(n, thickness))
	}
	mdlmAddLoftedRings(s, [][][3]float64{bot, top}, true, true, 2.0)
}

func mdlmAddSpiralPetroglyph(groove, inlay *mdlmSubmesh, origin, normal, right, up [3]float64, radius, turns float64) {
	n := mdlmNorm3(normal)
	r := mdlmNorm3(right)
	u := mdlmNorm3(up)
	steps := int(turns * 14)
	if steps < 12 {
		steps = 12
	}
	halfW := radius * 0.095
	for i := 0; i < steps; i++ {
		t0 := float64(i) / float64(steps)
		t1 := float64(i+1) / float64(steps)
		a0 := t0 * turns * 2 * math.Pi
		a1 := t1 * turns * 2 * math.Pi
		rad0 := (0.12 + 0.88*t0) * radius
		rad1 := (0.12 + 0.88*t1) * radius

		p0 := mdlmAdd3(origin, mdlmAdd3(mdlmScale3(r, math.Cos(a0)*rad0), mdlmScale3(u, math.Sin(a0)*rad0)))
		p1 := mdlmAdd3(origin, mdlmAdd3(mdlmScale3(r, math.Cos(a1)*rad1), mdlmScale3(u, math.Sin(a1)*rad1)))
		dir := mdlmNorm3(mdlmSub3(p1, p0))
		perp := mdlmNorm3(mdlmCross3(n, dir))

		// Slightly proud dark carved groove band.
		gOff := mdlmScale3(n, 0.008)
		g0 := mdlmAdd3(mdlmAdd3(p0, gOff), mdlmScale3(perp, -halfW*1.35))
		g1 := mdlmAdd3(mdlmAdd3(p0, gOff), mdlmScale3(perp, halfW*1.35))
		g2 := mdlmAdd3(mdlmAdd3(p1, gOff), mdlmScale3(perp, halfW*1.35))
		g3 := mdlmAdd3(mdlmAdd3(p1, gOff), mdlmScale3(perp, -halfW*1.35))
		mdlmAddQuad(groove, g0, g3, g2, g1, 4.0)

		// Inner bronze/ochre ritual inlay line.
		iOff := mdlmScale3(n, 0.015)
		q0 := mdlmAdd3(mdlmAdd3(p0, iOff), mdlmScale3(perp, -halfW*0.65))
		q1 := mdlmAdd3(mdlmAdd3(p0, iOff), mdlmScale3(perp, halfW*0.65))
		q2 := mdlmAdd3(mdlmAdd3(p1, iOff), mdlmScale3(perp, halfW*0.65))
		q3 := mdlmAdd3(mdlmAdd3(p1, iOff), mdlmScale3(perp, -halfW*0.65))
		mdlmAddQuad(inlay, q0, q1, q2, q3, 4.0)
	}
}

func mdlmAddLathe(s *mdlmSubmesh, cx, cy, cz float64, profile [][2]float64, segs int, uvScale float64) {
	if len(profile) < 2 || segs < 6 {
		return
	}
	rings := make([][][3]float64, 0, len(profile))
	for _, pt := range profile {
		rad := pt[0]
		if rad < 0.002 {
			rad = 0.002
		}
		ring := make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := (float64(i) / float64(segs)) * 2 * math.Pi
			ring[i] = [3]float64{
				cx + math.Cos(ang)*rad,
				cy + pt[1],
				cz + math.Sin(ang)*rad,
			}
		}
		rings = append(rings, ring)
	}
	mdlmAddLoftedRings(s, rings, true, true, uvScale)
}

func mdlmAddFlameTongue(s *mdlmSubmesh, cx, cy, cz, radius, height, leanX, leanZ float64, rng *mdlmRNG) {
	const segs = 6
	levels := []struct {
		t, r float64
	}{
		{0.00, 0.72},
		{0.32, 1.00},
		{0.68, 0.56},
		{1.00, 0.06},
	}
	rings := make([][][3]float64, len(levels))
	for li, lv := range levels {
		ring := make([][3]float64, segs)
		ox := cx + leanX*lv.t*lv.t
		oz := cz + leanZ*lv.t*lv.t
		y := cy + lv.t*height
		for i := 0; i < segs; i++ {
			ang := (float64(i)/float64(segs))*2*math.Pi + lv.t*0.5
			rr := radius * lv.r * (0.88 + rng.float64()*0.24)
			ring[i] = [3]float64{ox + math.Cos(ang)*rr, y, oz + math.Sin(ang)*rr}
		}
		rings[li] = ring
	}
	mdlmAddLoftedRings(s, rings, true, true, 2.0)
}

func mdlmAddBoxTransformed(s *mdlmSubmesh, center, halfExtents, rotXYZ [3]float64, uvScale float64) {
	hx, hy, hz := halfExtents[0], halfExtents[1], halfExtents[2]
	corners := [8][3]float64{
		{-hx, -hy, hz},  // 0
		{hx, -hy, hz},   // 1
		{hx, hy, hz},    // 2
		{-hx, hy, hz},   // 3
		{-hx, -hy, -hz}, // 4
		{hx, -hy, -hz},  // 5
		{hx, hy, -hz},   // 6
		{-hx, hy, -hz},  // 7
	}
	for i := range corners {
		p := mdlmRotateXYZ(corners[i], rotXYZ[0], rotXYZ[1], rotXYZ[2])
		corners[i] = [3]float64{center[0] + p[0], center[1] + p[1], center[2] + p[2]}
	}
	faces := [6][4]int{
		{0, 1, 2, 3}, // +Z
		{5, 4, 7, 6}, // -Z
		{4, 0, 3, 7}, // -X
		{1, 5, 6, 2}, // +X
		{3, 2, 6, 7}, // +Y
		{4, 5, 1, 0}, // -Y
	}
	for _, f := range faces {
		mdlmAddQuad(s, corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], uvScale)
	}
}

// -----------------------------------------------------------------------------
// Low-level mesh, math, and PRNG helpers (all prefixed with mdlm)
// -----------------------------------------------------------------------------

type mdlmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mdlmAddTri(s *mdlmSubmesh, a, b, c [3]float64, uvA, uvB, uvC [2]float64) {
	ab := mdlmSub3(b, a)
	ac := mdlmSub3(c, a)
	n := mdlmCross3(ab, ac)
	l := mdlmLen3(n)
	if l < 1e-10 {
		return
	}
	n = mdlmScale3(n, 1.0/l)
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}

	base := uint32(len(s.positions))
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	s.normals = append(s.normals, nv, nv, nv)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvB[0]), Y: float32(uvB[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func mdlmAddQuad(s *mdlmSubmesh, a, b, c, d [3]float64, uvScale float64) {
	uLen := mdlmLen3(mdlmSub3(b, a)) * uvScale
	vLen := mdlmLen3(mdlmSub3(d, a)) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}
	uvA := [2]float64{0, 0}
	uvB := [2]float64{uLen, 0}
	uvC := [2]float64{uLen, vLen}
	uvD := [2]float64{0, vLen}
	mdlmAddTri(s, a, b, c, uvA, uvB, uvC)
	mdlmAddTri(s, a, c, d, uvA, uvC, uvD)
}

func mdlmAddLoftedRings(s *mdlmSubmesh, rings [][][3]float64, capBottom, capTop bool, uvScale float64) {
	if len(rings) < 2 {
		return
	}
	n := len(rings[0])
	if n < 3 {
		return
	}

	// Compute overall centroid to guarantee outward-facing winding.
	var centroid [3]float64
	count := 0
	for _, ring := range rings {
		for _, p := range ring {
			centroid[0] += p[0]
			centroid[1] += p[1]
			centroid[2] += p[2]
			count++
		}
	}
	if count > 0 {
		centroid = mdlmScale3(centroid, 1.0/float64(count))
	}

	for ri := 0; ri < len(rings)-1; ri++ {
		r0 := rings[ri]
		r1 := rings[ri+1]
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			a, b, c, d := r0[i], r0[j], r1[j], r1[i]
			mid := mdlmScale3(mdlmAdd3(mdlmAdd3(a, b), mdlmAdd3(c, d)), 0.25)
			outDir := mdlmSub3(mid, centroid)
			faceN := mdlmCross3(mdlmSub3(b, a), mdlmSub3(c, a))
			if mdlmDot3(faceN, outDir) < 0 {
				mdlmAddQuad(s, a, d, c, b, uvScale)
			} else {
				mdlmAddQuad(s, a, b, c, d, uvScale)
			}
		}
	}

	if capBottom {
		ring := rings[0]
		var center [3]float64
		for _, p := range ring {
			center = mdlmAdd3(center, p)
		}
		center = mdlmScale3(center, 1.0/float64(n))
		outDir := mdlmSub3(center, centroid)
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			p0, p1 := ring[i], ring[j]
			fn := mdlmCross3(mdlmSub3(p0, center), mdlmSub3(p1, center))
			uvC := [2]float64{0.5, 0.5}
			uv0 := [2]float64{0.5 + 0.5*math.Cos(float64(i)*2*math.Pi/float64(n)), 0.5 + 0.5*math.Sin(float64(i)*2*math.Pi/float64(n))}
			uv1 := [2]float64{0.5 + 0.5*math.Cos(float64(j)*2*math.Pi/float64(n)), 0.5 + 0.5*math.Sin(float64(j)*2*math.Pi/float64(n))}
			if mdlmDot3(fn, outDir) < 0 {
				mdlmAddTri(s, center, p1, p0, uvC, uv1, uv0)
			} else {
				mdlmAddTri(s, center, p0, p1, uvC, uv0, uv1)
			}
		}
	}

	if capTop {
		ring := rings[len(rings)-1]
		var center [3]float64
		for _, p := range ring {
			center = mdlmAdd3(center, p)
		}
		center = mdlmScale3(center, 1.0/float64(n))
		outDir := mdlmSub3(center, centroid)
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			p0, p1 := ring[i], ring[j]
			fn := mdlmCross3(mdlmSub3(p0, center), mdlmSub3(p1, center))
			uvC := [2]float64{0.5, 0.5}
			uv0 := [2]float64{0.5 + 0.5*math.Cos(float64(i)*2*math.Pi/float64(n)), 0.5 + 0.5*math.Sin(float64(i)*2*math.Pi/float64(n))}
			uv1 := [2]float64{0.5 + 0.5*math.Cos(float64(j)*2*math.Pi/float64(n)), 0.5 + 0.5*math.Sin(float64(j)*2*math.Pi/float64(n))}
			if mdlmDot3(fn, outDir) < 0 {
				mdlmAddTri(s, center, p1, p0, uvC, uv1, uv0)
			} else {
				mdlmAddTri(s, center, p0, p1, uvC, uv0, uv1)
			}
		}
	}
}

func mdlmRotateXYZ(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	return [3]float64{x, y, z}
}

func mdlmAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mdlmSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mdlmScale3(a [3]float64, k float64) [3]float64 {
	return [3]float64{a[0] * k, a[1] * k, a[2] * k}
}

func mdlmDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mdlmCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mdlmLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mdlmNorm3(a [3]float64) [3]float64 {
	l := mdlmLen3(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return mdlmScale3(a, 1.0/l)
}

func mdlmSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mdlmSRGB3(r, g, b float64) [3]float64 {
	return [3]float64{mdlmSRGBToLinear(r), mdlmSRGBToLinear(g), mdlmSRGBToLinear(b)}
}

func mdlmCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.IsNaN(v[i]) || math.IsInf(v[i], 0) || math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

type mdlmRNG struct {
	state uint64
}

func mdlmNewRNG(seed int64) *mdlmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mdlmRNG{state: s}
}

func (r *mdlmRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mdlmRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mdlmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdolmen-*.tmp")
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
