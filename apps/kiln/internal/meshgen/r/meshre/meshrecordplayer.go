package meshre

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
	mrcpDefaultPreset  = "hifi"
	mrcpDefaultScale   = 1.0
	mrcpDefaultCover   = true
	mrcpDefaultRecords = 8
	mrcpDefaultSeed    = int64(1)
	mrcpMinRecords     = 0
	mrcpMaxRecords     = 12
	mrcpDefaultSegs    = 28
)

var MeshrecordplayerCommand = &clikit.Command{
	Name:    "meshrecordplayer",
	Summary: "Generate procedural vinyl turntable, stereo console, suitcase, DJ deck, audiophile rig, and record crate GLBs",
	Define:  mrcpDefine,
}

type mrcpOptions struct {
	preset    string
	scale     float64
	cover     bool
	coverOpen float64
	records   int
	finish    string
	seed      int64
}

type mrcpReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	Cover       bool       `json:"cover"`
	CoverOpen   float64    `json:"coverOpen"`
	Records     int        `json:"records"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mrcpResult struct {
	clikit.Result
	mrcpReport
}

func mrcpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		preset    string
		scale     float64
		cover     bool
		coverOpen float64
		records   int
		finish    string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mrcpDefaultPreset, "record player `style`: hifi, console, suitcase, dj, audiophile, or crate")
	fs.Float64Var(&scale, "scale", mrcpDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&cover, "cover", mrcpDefaultCover, "include hinged clear tinted acrylic dust cover (or suitcase speaker lid)")
	fs.Float64Var(&coverOpen, "cover-open", 0, "dust cover opening `fraction` in [0, 1]: 1 props the hinged cover open at 45 degrees")
	fs.IntVar(&records, "records", mrcpDefaultRecords, "number of upright vinyl LP sleeves in console or crate (0..12)")
	fs.StringVar(&finish, "finish", "", "body and cabinet `finish`: walnut, black, silver, teal, or red (empty uses style default)")
	fs.Int64Var(&seed, "seed", mrcpDefaultSeed, "deterministic PRNG `seed` for vinyl sleeve order, colors, and subtle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh recordplayer takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh recordplayer needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "hifi", "console", "suitcase", "dj", "audiophile", "crate":
		default:
			return clikit.Usagef("-style must be hifi, console, suitcase, dj, audiophile, or crate, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(coverOpen) || math.IsInf(coverOpen, 0) || coverOpen < 0 || coverOpen > 1 {
			return clikit.Usagef("-cover-open must be in [0, 1], got %v", coverOpen)
		}
		if records < mrcpMinRecords || records > mrcpMaxRecords {
			return clikit.Usagef("-records must be in [%d, %d], got %d", mrcpMinRecords, mrcpMaxRecords, records)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "walnut", "black", "silver", "teal", "red":
			default:
				return clikit.Usagef("-finish must be walnut, black, silver, teal, or red, got %q", finish)
			}
		}

		opts := mrcpOptions{
			preset:    preset,
			scale:     scale,
			cover:     cover,
			coverOpen: coverOpen,
			records:   records,
			finish:    finish,
			seed:      seed,
		}

		rep, err := mrcpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrcpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshrecordplayer"},
			mrcpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, cover=%t, open=%g, records=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Cover, rep.CoverOpen, rep.Records,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrcpResolveFinish(preset, finish string) string {
	if finish != "" {
		return finish
	}
	switch preset {
	case "suitcase":
		return "teal"
	case "dj":
		return "silver"
	default:
		return "walnut"
	}
}

func mrcpFinishMaterial(finish string) scenemodel.Material {
	switch finish {
	case "black":
		return scenemodel.Material{
			Name:      "plinth_black",
			BaseColor: mrcpLinearRGBA(0.11, 0.11, 0.13, 1.0),
			Roughness: 0.38,
			Metallic:  0.08,
		}
	case "silver":
		return scenemodel.Material{
			Name:      "plinth_silver",
			BaseColor: mrcpLinearRGBA(0.72, 0.74, 0.77, 1.0),
			Roughness: 0.32,
			Metallic:  0.76,
		}
	case "teal":
		return scenemodel.Material{
			Name:      "plinth_teal",
			BaseColor: mrcpLinearRGBA(0.17, 0.48, 0.47, 1.0),
			Roughness: 0.56,
			Metallic:  0.04,
		}
	case "red":
		return scenemodel.Material{
			Name:      "plinth_red",
			BaseColor: mrcpLinearRGBA(0.62, 0.14, 0.16, 1.0),
			Roughness: 0.48,
			Metallic:  0.04,
		}
	default:
		return scenemodel.Material{
			Name:      "plinth_walnut",
			BaseColor: mrcpLinearRGBA(0.42, 0.24, 0.13, 1.0),
			Roughness: 0.42,
			Metallic:  0.02,
		}
	}
}

type mrcpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mrcpBuilders struct {
	plinth   *mrcpSubmesh
	wood     *mrcpSubmesh
	aluminum *mrcpSubmesh
	vinyl    *mrcpSubmesh
	label    *mrcpSubmesh
	brass    *mrcpSubmesh
	grille   *mrcpSubmesh
	acrylic  *mrcpSubmesh
	glow     *mrcpSubmesh
	sleeves  [4]*mrcpSubmesh
}

func mrcpNewBuilders() *mrcpBuilders {
	b := &mrcpBuilders{
		plinth:   &mrcpSubmesh{},
		wood:     &mrcpSubmesh{},
		aluminum: &mrcpSubmesh{},
		vinyl:    &mrcpSubmesh{},
		label:    &mrcpSubmesh{},
		brass:    &mrcpSubmesh{},
		grille:   &mrcpSubmesh{},
		acrylic:  &mrcpSubmesh{},
		glow:     &mrcpSubmesh{},
	}
	for i := range b.sleeves {
		b.sleeves[i] = &mrcpSubmesh{}
	}
	return b
}

func (b *mrcpBuilders) allSubmeshes() []*mrcpSubmesh {
	return []*mrcpSubmesh{
		b.plinth, b.wood, b.aluminum, b.vinyl, b.label,
		b.brass, b.grille, b.acrylic, b.glow,
		b.sleeves[0], b.sleeves[1], b.sleeves[2], b.sleeves[3],
	}
}

func mrcpBuild(opts mrcpOptions) (*scenemodel.Built, mrcpReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.preset))
	if preset == "" {
		preset = mrcpDefaultPreset
	}
	switch preset {
	case "hifi", "console", "suitcase", "dj", "audiophile", "crate":
	default:
		return nil, mrcpReport{}, fmt.Errorf("gen mesh recordplayer: unknown style %q", preset)
	}
	scale := opts.scale
	if scale == 0 {
		scale = mrcpDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return nil, mrcpReport{}, fmt.Errorf("gen mesh recordplayer: invalid scale %v", scale)
	}
	if opts.records < mrcpMinRecords || opts.records > mrcpMaxRecords {
		return nil, mrcpReport{}, fmt.Errorf("gen mesh recordplayer: records %d out of range [%d, %d]", opts.records, mrcpMinRecords, mrcpMaxRecords)
	}

	finish := mrcpResolveFinish(preset, strings.ToLower(strings.TrimSpace(opts.finish)))
	rng := mrcpNewRNG(opts.seed)
	b := mrcpNewBuilders()

	switch preset {
	case "hifi":
		mrcpBuildHiFi(b, opts, rng)
	case "console":
		mrcpBuildConsole(b, opts, rng)
	case "suitcase":
		mrcpBuildSuitcase(b, opts, rng)
	case "dj":
		mrcpBuildDJ(b, opts, rng)
	case "audiophile":
		mrcpBuildAudiophile(b, opts, rng)
	case "crate":
		mrcpBuildCrate(b, opts, rng)
	}

	// Scale uniformly and ground cleanly at Y = 0.
	subs := b.allSubmeshes()
	minY := math.Inf(1)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].X *= float32(scale)
			s.positions[i].Y *= float32(scale)
			s.positions[i].Z *= float32(scale)
			if y := float64(s.positions[i].Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		shift := float32(minY)
		for _, s := range subs {
			for i := range s.positions {
				s.positions[i].Y -= shift
			}
		}
	}

	type mrcpMatSpec struct {
		sub *mrcpSubmesh
		mat scenemodel.Material
	}
	specs := []mrcpMatSpec{
		{
			sub: b.plinth,
			mat: mrcpFinishMaterial(finish),
		},
		{
			sub: b.wood,
			mat: scenemodel.Material{
				Name:      "crate_wood",
				BaseColor: mrcpLinearRGBA(0.64, 0.47, 0.29, 1.0),
				Roughness: 0.72,
				Metallic:  0.0,
			},
		},
		{
			sub: b.aluminum,
			mat: scenemodel.Material{
				Name:      "machined_aluminum",
				BaseColor: mrcpLinearRGBA(0.79, 0.81, 0.84, 1.0),
				Roughness: 0.24,
				Metallic:  0.88,
			},
		},
		{
			sub: b.vinyl,
			mat: scenemodel.Material{
				Name:      "grooved_vinyl",
				BaseColor: mrcpLinearRGBA(0.06, 0.06, 0.08, 1.0),
				Roughness: 0.22,
				Metallic:  0.04,
			},
		},
		{
			sub: b.label,
			mat: scenemodel.Material{
				Name:      "record_label",
				BaseColor: mrcpLinearRGBA(0.78, 0.17, 0.16, 1.0),
				Roughness: 0.58,
				Metallic:  0.04,
			},
		},
		{
			sub: b.brass,
			mat: scenemodel.Material{
				Name:      "brass_hardware",
				BaseColor: mrcpLinearRGBA(0.83, 0.65, 0.23, 1.0),
				Roughness: 0.26,
				Metallic:  0.86,
			},
		},
		{
			sub: b.grille,
			mat: scenemodel.Material{
				Name:      "speaker_grille",
				BaseColor: mrcpLinearRGBA(0.16, 0.15, 0.14, 1.0),
				Roughness: 0.90,
				Metallic:  0.0,
			},
		},
		{
			sub: b.acrylic,
			mat: scenemodel.Material{
				Name:        "acrylic_dust_cover",
				BaseColor:   math3d.Vec4{X: 0.76, Y: 0.83, Z: 0.88, W: 0.34},
				Roughness:   0.08,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: b.glow,
			mat: scenemodel.Material{
				Name:      "tube_glow",
				BaseColor: math3d.Vec4{X: 0.98, Y: 0.72, Z: 0.30, W: 1.0},
				Emissive:  math3d.Vec3{X: 1.75, Y: 0.94, Z: 0.28},
				Roughness: 0.18,
				Metallic:  0.04,
			},
		},
		{
			sub: b.sleeves[0],
			mat: scenemodel.Material{
				Name:      "vinyl_sleeve_ochre",
				BaseColor: mrcpLinearRGBA(0.84, 0.61, 0.17, 1.0),
				Roughness: 0.64,
				Metallic:  0.0,
			},
		},
		{
			sub: b.sleeves[1],
			mat: scenemodel.Material{
				Name:      "vinyl_sleeve_cobalt",
				BaseColor: mrcpLinearRGBA(0.16, 0.33, 0.56, 1.0),
				Roughness: 0.64,
				Metallic:  0.0,
			},
		},
		{
			sub: b.sleeves[2],
			mat: scenemodel.Material{
				Name:      "vinyl_sleeve_crimson",
				BaseColor: mrcpLinearRGBA(0.73, 0.23, 0.19, 1.0),
				Roughness: 0.64,
				Metallic:  0.0,
			},
		},
		{
			sub: b.sleeves[3],
			mat: scenemodel.Material{
				Name:      "vinyl_sleeve_sage",
				BaseColor: mrcpLinearRGBA(0.24, 0.49, 0.36, 1.0),
				Roughness: 0.64,
				Metallic:  0.0,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.sub.positions,
				Normals:   s.sub.normals,
				UVs:       s.sub.uvs,
				Indices:   s.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.mat.Name)
		if s.mat.Emissive.X > 0 || s.mat.Emissive.Y > 0 || s.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("record_player")
	if err := root.AddChild(node); err != nil {
		return nil, mrcpReport{}, fmt.Errorf("gen mesh recordplayer: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"record_player": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "record_player",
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

	rep := mrcpReport{
		Preset:      preset,
		Finish:      finish,
		Scale:       scale,
		Cover:       opts.cover,
		CoverOpen:   opts.coverOpen,
		Records:     opts.records,
		Seed:        opts.seed,
		HasEmissive: hasEmissive,
		Materials:   matNames,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mrcpCleanVec3(bMin),
		BoundsMax:   mrcpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrcpWriteGLB(outPath string, opts mrcpOptions) (mrcpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrcpReport{}, errors.New("gen mesh recordplayer: output path is required")
	}

	built, rep, err := mrcpBuild(opts)
	if err != nil {
		return mrcpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrcpReport{}, fmt.Errorf("gen mesh recordplayer: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrcpReport{}, fmt.Errorf("gen mesh recordplayer: mkdir: %w", err)
	}
	if err := mrcpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrcpReport{}, fmt.Errorf("gen mesh recordplayer: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

func mrcpBuildHiFi(b *mrcpBuilders, opts mrcpOptions, rng *mrcpRNG) {
	mrcpAddTurntableDeck(b, 0, 0, 0, opts.cover, opts.coverOpen, false, rng)
}

func mrcpBuildConsole(b *mrcpBuilders, opts mrcpOptions, rng *mrcpRNG) {
	// Mid-century modern 1960s stereo credenza cabinet on tapered brass-tipped legs.
	const (
		cabW      = 1.38
		cabD      = 0.44
		legH      = 0.24
		carcassH  = 0.46
		deckY     = legH + carcassH
		panelT    = 0.024
		backT     = 0.014
		splayOutX = 0.045
		splayOutZ = 0.032
	)

	// 4 splayed mid-century tapered legs with brass ferrules at the floor.
	legOffsets := [4][2]float64{
		{-cabW*0.5 + 0.09, -cabD*0.5 + 0.07},
		{cabW*0.5 - 0.09, -cabD*0.5 + 0.07},
		{-cabW*0.5 + 0.09, cabD*0.5 - 0.07},
		{cabW*0.5 - 0.09, cabD*0.5 - 0.07},
	}
	for _, lo := range legOffsets {
		sx := 1.0
		if lo[0] < 0 {
			sx = -1.0
		}
		sz := 1.0
		if lo[1] < 0 {
			sz = -1.0
		}
		top := [3]float64{lo[0], legH + 0.004, lo[1]}
		mid := [3]float64{lo[0] + sx*splayOutX*0.72, legH * 0.28, lo[1] + sz*splayOutZ*0.72}
		bot := [3]float64{lo[0] + sx*splayOutX, 0, lo[1] + sz*splayOutZ}
		b.plinth.addCylinderAxis(top, mid, 0.022, 0.015, 14, true, false)
		b.brass.addCylinderAxis(mid, bot, 0.0155, 0.012, 14, false, true)
	}

	// Lower stretcher rail frame under credenza.
	b.plinth.addBox(0, legH-0.012, 0, cabW-0.14, 0.024, cabD-0.12)

	// Credenza outer carcass: bottom, top, left, right, back.
	b.plinth.addBox(0, legH+panelT*0.5, 0, cabW, panelT, cabD)
	b.plinth.addBox(0, deckY-panelT*0.5, 0, cabW, panelT, cabD)
	b.plinth.addBox(-cabW*0.5+panelT*0.5, legH+carcassH*0.5, 0, panelT, carcassH-panelT*2, cabD)
	b.plinth.addBox(cabW*0.5-panelT*0.5, legH+carcassH*0.5, 0, panelT, carcassH-panelT*2, cabD)
	b.plinth.addBox(0, legH+carcassH*0.5, -cabD*0.5+backT*0.5, cabW-panelT*2, carcassH-panelT*2, backT)

	// Vertical dividers creating left/right vinyl cubbies and center amplifier bay.
	divX := 0.24
	b.plinth.addBox(-divX, legH+carcassH*0.5, 0.005, panelT*0.8, carcassH-panelT*2, cabD-backT-0.01)
	b.plinth.addBox(divX, legH+carcassH*0.5, 0.005, panelT*0.8, carcassH-panelT*2, cabD-backT-0.01)

	// Center bay mid-shelf and vintage receiver faceplate with brass knobs.
	midY := legH + carcassH*0.52
	b.plinth.addBox(0, midY, 0.005, divX*2-panelT, panelT*0.75, cabD-backT-0.02)
	b.aluminum.addBox(0, legH+panelT+0.075, cabD*0.5-0.04, divX*1.72, 0.11, 0.04)
	b.vinyl.addBox(-0.04, legH+panelT+0.088, cabD*0.5-0.018, divX*0.88, 0.036, 0.008)
	for i := 0; i < 3; i++ {
		kx := 0.08 + float64(i)*0.042
		b.brass.addCylinderAxis(
			[3]float64{kx, legH + panelT + 0.068, cabD*0.5 - 0.02},
			[3]float64{kx, legH + panelT + 0.068, cabD*0.5 + 0.002},
			0.013, 0.012, 12, true, true,
		)
	}

	// Upright vinyl LP sleeves packed into left and right lower cubbies.
	innerFloorY := legH + panelT
	leftCount := opts.records / 2
	rightCount := opts.records - leftCount
	if leftCount > 0 {
		mrcpAddVinylSleevesRow(b, -cabW*0.5+panelT+0.04, -divX-panelT-0.03, innerFloorY, 0.02, leftCount, rng, false)
	}
	if rightCount > 0 {
		mrcpAddVinylSleevesRow(b, divX+panelT+0.03, cabW*0.5-panelT-0.04, innerFloorY, 0.02, rightCount, rng, false)
	}

	// Turntable centered on top of the credenza.
	mrcpAddTurntableDeck(b, 0, deckY, 0.01, opts.cover, opts.coverOpen, false, rng)

	// Pair of bookshelf speakers flanking the turntable on top of the credenza.
	mrcpAddBookshelfSpeaker(b, -0.49, deckY, -0.01, 0.21, 0.30, 0.22)
	mrcpAddBookshelfSpeaker(b, 0.49, deckY, -0.01, 0.21, 0.30, 0.22)
}

func mrcpBuildSuitcase(b *mrcpBuilders, opts mrcpOptions, rng *mrcpRNG) {
	// Retro portable faux-leather suitcase turntable with open hinged speaker lid and brass latches.
	const (
		caseW = 0.38
		caseD = 0.29
		caseH = 0.11
		footH = 0.010
		baseY = footH
		deckY = baseY + caseH
		wallT = 0.016
	)

	// 4 small rubber feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.vinyl.addCylinderY(sx*(caseW*0.5-0.035), 0, footH, sz*(caseD*0.5-0.035), 0.014, 0.012, 12, true, true)
		}
	}

	// Lower suitcase box with slight recessed deck well.
	b.plinth.addBox(0, baseY+caseH*0.44, 0, caseW, caseH*0.88, caseD)
	// Raised perimeter rim framing the turntable well.
	b.plinth.addBox(0, deckY-0.008, -caseD*0.5+wallT*0.5, caseW, 0.016, wallT)
	b.plinth.addBox(0, deckY-0.008, caseD*0.5-wallT*0.5, caseW, 0.016, wallT)
	b.plinth.addBox(-caseW*0.5+wallT*0.5, deckY-0.008, 0, wallT, 0.016, caseD-wallT*2)
	b.plinth.addBox(caseW*0.5-wallT*0.5, deckY-0.008, 0, wallT, 0.016, caseD-wallT*2)
	// Interior felt/vinyl deck liner.
	b.vinyl.addBox(0, deckY-0.012, 0, caseW-wallT*2, 0.006, caseD-wallT*2)

	// Brass corner protectors on bottom & top rim corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (caseW*0.5 - 0.008)
			cz := sz * (caseD*0.5 - 0.008)
			b.brass.addBox(cx, baseY+0.014, cz, 0.024, 0.028, 0.024)
			b.brass.addBox(cx, deckY-0.014, cz, 0.024, 0.028, 0.024)
		}
	}

	// Two front brass latches and front carrying handle.
	for _, lx := range []float64{-0.115, 0.115} {
		b.brass.addBox(lx, baseY+caseH*0.64, caseD*0.5+0.006, 0.028, 0.038, 0.012)
		b.brass.addBox(lx, baseY+caseH*0.76, caseD*0.5+0.011, 0.020, 0.014, 0.008)
	}
	// Handle brackets + arched leatherette grip.
	for _, hx := range []float64{-0.055, 0.055} {
		b.brass.addBox(hx, baseY+caseH*0.48, caseD*0.5+0.008, 0.016, 0.024, 0.016)
	}
	b.plinth.addBox(0, baseY+caseH*0.48, caseD*0.5+0.024, 0.125, 0.018, 0.014)

	// Compact platter, vinyl record, crimson center label, and tonearm inside well.
	wellY := deckY - 0.009
	px, pz := -0.042, 0.004
	mrcpAddPlatterAndLP(b, px, wellY, pz, 0.112, 0.106, false, rng)
	mrcpAddSTonearm(b, 0.118, wellY, -0.072, px+0.048, wellY+0.025, pz+0.028, 0.78)

	// Front-right volume & speed knobs.
	for i := 0; i < 2; i++ {
		kx := 0.115 + float64(i)*0.036
		b.brass.addCylinderY(kx, wellY, wellY+0.018, 0.088, 0.011, 0.010, 14, true, true)
	}

	// Open hinged speaker lid on rear edge.
	if opts.cover {
		lidAngle := 96.0
		if opts.coverOpen > 0 {
			lidAngle = 96.0 + (45.0-96.0)*opts.coverOpen
		}
		rad := -lidAngle * math.Pi / 180.0
		hingeY := deckY
		hingeZ := -caseD * 0.5

		// Rear brass hinges.
		for _, hx := range []float64{-0.12, 0.12} {
			b.brass.addBox(hx, hingeY, hingeZ-0.004, 0.030, 0.018, 0.012)
		}

		// Lid shell rotated around X axis at (hingeY, hingeZ).
		lidH := 0.048
		// Lid top/outer panel.
		mrcpAddBoxRotX(b.plinth, 0, lidH-0.007, caseD*0.5, caseW, 0.014, caseD, hingeY, hingeZ, rad)
		// Lid perimeter walls.
		mrcpAddBoxRotX(b.plinth, 0, lidH*0.5, 0.008, caseW, lidH, 0.016, hingeY, hingeZ, rad)
		mrcpAddBoxRotX(b.plinth, 0, lidH*0.5, caseD-0.008, caseW, lidH, 0.016, hingeY, hingeZ, rad)
		mrcpAddBoxRotX(b.plinth, -caseW*0.5+0.008, lidH*0.5, caseD*0.5, 0.016, lidH, caseD-0.032, hingeY, hingeZ, rad)
		mrcpAddBoxRotX(b.plinth, caseW*0.5-0.008, lidH*0.5, caseD*0.5, 0.016, lidH, caseD-0.032, hingeY, hingeZ, rad)

		// Dual built-in lid speakers with woven grilles and brass trim rings.
		for _, sx := range []float64{-0.095, 0.095} {
			mrcpAddBoxRotX(b.grille, sx, lidH-0.018, caseD*0.50, 0.125, 0.010, 0.115, hingeY, hingeZ, rad)
			mrcpAddBoxRotX(b.brass, sx, lidH-0.022, caseD*0.50, 0.132, 0.004, 0.122, hingeY, hingeZ, rad)
		}
		// Metal lid support stay arm on left side.
		stayTop := mrcpRotatePointX([3]float64{-caseW*0.5 + 0.022, 0.018, 0.12}, hingeY, hingeZ, rad)
		b.aluminum.addCylinderAxis([3]float64{-caseW*0.5 + 0.022, deckY - 0.004, -0.02}, stayTop, 0.0035, 0.0035, 8, true, true)
	}
}

func mrcpBuildDJ(b *mrcpBuilders, opts mrcpOptions, rng *mrcpRNG) {
	// Heavy matte-silver/black direct-drive Technics SL-1200 style turntable.
	mrcpAddTurntableDeck(b, 0, 0, 0, opts.cover, opts.coverOpen, true, rng)
}

func mrcpBuildAudiophile(b *mrcpBuilders, opts mrcpOptions, rng *mrcpRNG) {
	// High-end stacked hi-fi listening rig: 2-tier rack with vacuum-tube stereo amp,
	// top turntable, and flanking floorstanding tower speakers.
	const (
		rackW    = 0.54
		rackD    = 0.42
		shelf1Y  = 0.08
		shelf2Y  = 0.36
		shelfT   = 0.024
		postR    = 0.014
		speakerX = 0.50
		speakerW = 0.24
		speakerD = 0.30
		speakerH = 0.94
		spikeH   = 0.026
	)

	// 4 vertical machined aluminum rack posts grounded at Y = 0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (rackW*0.5 - 0.032)
			pz := sz * (rackD*0.5 - 0.032)
			b.brass.addConeY(px, 0, 0.024, pz, 0.014, 0.003, 12)
			b.aluminum.addCylinderY(px, 0.024, shelf2Y+0.006, pz, postR, postR, 14, true, true)
		}
	}
	// Rack shelves.
	b.plinth.addBox(0, shelf1Y-shelfT*0.5, 0, rackW, shelfT, rackD)
	b.plinth.addBox(0, shelf2Y-shelfT*0.5, 0, rackW, shelfT, rackD)

	// Glowing Vacuum-Tube Stereo Amplifier on lower shelf.
	ampBaseY := shelf1Y
	ampW, ampD, ampH := 0.42, 0.32, 0.082
	// Brushed aluminum chassis + walnut side cheeks.
	b.aluminum.addBox(0, ampBaseY+ampH*0.5, 0, ampW-0.028, ampH, ampD)
	b.plinth.addBox(-ampW*0.5+0.008, ampBaseY+ampH*0.5, 0, 0.016, ampH, ampD+0.006)
	b.plinth.addBox(ampW*0.5-0.008, ampBaseY+ampH*0.5, 0, 0.016, ampH, ampD+0.006)

	// 3 heavy rear output/power transformer housings.
	for _, tx := range []float64{-0.125, 0.0, 0.125} {
		b.vinyl.addBox(tx, ampBaseY+ampH+0.052, -0.085, 0.095, 0.104, 0.105)
		b.brass.addBox(tx, ampBaseY+ampH+0.105, -0.085, 0.082, 0.005, 0.092)
	}

	// 4 glowing vacuum tubes along the front deck of the amplifier.
	tubeXs := []float64{-0.135, -0.045, 0.045, 0.135}
	for _, tx := range tubeXs {
		tz := 0.065
		// Ceramic/brass tube socket collar.
		b.brass.addCylinderY(tx, ampBaseY+ampH, ampBaseY+ampH+0.014, tz, 0.020, 0.019, 16, true, true)
		// Glowing orange-amber vacuum tube filament core.
		b.glow.addCylinderY(tx, ampBaseY+ampH+0.014, ampBaseY+ampH+0.078, tz, 0.011, 0.009, 14, true, true)
		b.glow.addConeY(tx, ampBaseY+ampH+0.078, ampBaseY+ampH+0.092, tz, 0.009, 0.003, 14)
		// Clear glass envelope around tube.
		b.acrylic.addCylinderY(tx, ampBaseY+ampH+0.012, ampBaseY+ampH+0.094, tz, 0.017, 0.016, 16, false, true)
	}

	// Front amplifier faceplate controls: dual rotary knobs & illuminated power indicator.
	for _, kx := range []float64{-0.145, 0.145} {
		b.brass.addCylinderAxis(
			[3]float64{kx, ampBaseY + ampH*0.5, ampD * 0.5},
			[3]float64{kx, ampBaseY + ampH*0.5, ampD*0.5 + 0.024},
			0.021, 0.019, 18, true, true,
		)
	}
	b.glow.addCylinderAxis(
		[3]float64{0, ampBaseY + ampH*0.5, ampD * 0.5},
		[3]float64{0, ampBaseY + ampH*0.5, ampD*0.5 + 0.008},
		0.007, 0.007, 12, true, true,
	)

	// Audiophile turntable resting on top shelf.
	mrcpAddTurntableDeck(b, 0, shelf2Y, 0, opts.cover, opts.coverOpen, false, rng)

	// Flanking pair of floorstanding tower speakers on brass isolation spikes.
	for _, side := range []float64{-1, 1} {
		sx := side * speakerX
		// 4 brass floor spikes.
		for _, dx := range []float64{-1, 1} {
			for _, dz := range []float64{-1, 1} {
				b.brass.addConeY(sx+dx*(speakerW*0.5-0.025), 0, spikeH, dz*(speakerD*0.5-0.025), 0.012, 0.002, 10)
			}
		}
		// Speaker tower cabinet.
		b.plinth.addBox(sx, spikeH+speakerH*0.5, 0, speakerW, speakerH, speakerD)
		// Dark recessed baffle & speaker grille lower section.
		b.grille.addBox(sx, spikeH+speakerH*0.5, speakerD*0.5+0.004, speakerW-0.032, speakerH-0.048, 0.010)
		// Twin machined aluminum woofer trim rings + upper tweeter dome.
		driverYs := []float64{spikeH + 0.28, spikeH + 0.52}
		for _, dy := range driverYs {
			b.aluminum.addCylinderAxis(
				[3]float64{sx, dy, speakerD*0.5 + 0.006},
				[3]float64{sx, dy, speakerD*0.5 + 0.016},
				0.072, 0.064, 22, true, true,
			)
			b.vinyl.addCylinderAxis(
				[3]float64{sx, dy, speakerD*0.5 + 0.015},
				[3]float64{sx, dy, speakerD*0.5 + 0.022},
				0.024, 0.014, 16, true, true,
			)
		}
		// Tweeter.
		ty := spikeH + 0.76
		b.brass.addCylinderAxis(
			[3]float64{sx, ty, speakerD*0.5 + 0.006},
			[3]float64{sx, ty, speakerD*0.5 + 0.016},
			0.036, 0.030, 18, true, true,
		)
		b.aluminum.addCylinderAxis(
			[3]float64{sx, ty, speakerD*0.5 + 0.015},
			[3]float64{sx, ty, speakerD*0.5 + 0.020},
			0.014, 0.006, 14, true, true,
		)
	}
}

func mrcpBuildCrate(b *mrcpBuilders, opts mrcpOptions, rng *mrcpRNG) {
	// Turntable on the left paired with a slatted wooden milk crate overflowing with upright vinyl records.
	mrcpAddTurntableDeck(b, -0.24, 0, 0, opts.cover, opts.coverOpen, false, rng)

	// Slatted wooden record crate on the right, grounded at Y = 0.
	const (
		cx     = 0.26
		cz     = 0.0
		crateW = 0.36
		crateD = 0.36
		crateH = 0.31
		postW  = 0.026
		slatT  = 0.014
		slatH  = 0.072
	)

	// 4 vertical corner posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := cx + sx*(crateW*0.5-postW*0.5)
			pz := cz + sz*(crateD*0.5-postW*0.5)
			b.wood.addBox(px, crateH*0.5, pz, postW, crateH, postW)
			// Brass corner reinforcement brackets at bottom and top.
			b.brass.addBox(px+sx*0.003, 0.028, pz+sz*0.003, postW+0.004, 0.032, postW+0.004)
			b.brass.addBox(px+sx*0.003, crateH-0.028, pz+sz*0.003, postW+0.004, 0.032, postW+0.004)
		}
	}

	// Bottom slats.
	for i := 0; i < 4; i++ {
		zOff := -crateD*0.36 + float64(i)*(crateD*0.24)
		b.wood.addBox(cx, slatT*0.5, cz+zOff, crateW-0.01, slatT, 0.068)
	}

	// 3 horizontal slats per side (front/back and left/right).
	slatYs := []float64{0.055, 0.155, 0.255}
	for _, sy := range slatYs {
		b.wood.addBox(cx, sy, cz-crateD*0.5+slatT*0.5, crateW, slatH, slatT)
		b.wood.addBox(cx, sy, cz+crateD*0.5-slatT*0.5, crateW, slatH, slatT)
		b.wood.addBox(cx-crateW*0.5+slatT*0.5, sy, cz, slatT, slatH, crateD-slatT*2)
		b.wood.addBox(cx+crateW*0.5-slatT*0.5, sy, cz, slatT, slatH, crateD-slatT*2)
	}

	// Overflowing upright vinyl LP sleeves inside the crate.
	if opts.records > 0 {
		mrcpAddVinylSleevesRow(b, cx-crateW*0.5+0.038, cx+crateW*0.5-0.038, slatT+0.002, cz, opts.records, rng, true)
	}
}

// -----------------------------------------------------------------------------
// Shared sub-assembly builders
// -----------------------------------------------------------------------------

func mrcpAddTurntableDeck(b *mrcpBuilders, cx, baseY, cz float64, cover bool, coverOpen float64, djMode bool, rng *mrcpRNG) {
	const (
		footH   = 0.014
		plinthW = 0.44
		plinthD = 0.35
		plinthH = 0.056
	)
	deckY := baseY + footH + plinthH

	// 4 isolation feet grounded on baseY.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := cx + sx*(plinthW*0.5-0.042)
			fz := cz + sz*(plinthD*0.5-0.042)
			b.vinyl.addCylinderY(fx, baseY, baseY+footH*0.72, fz, 0.022, 0.024, 16, true, true)
			b.brass.addCylinderY(fx, baseY+footH*0.72, baseY+footH, fz, 0.023, 0.021, 16, false, true)
		}
	}

	// Main beveled plinth.
	b.plinth.addBox(cx, baseY+footH+plinthH*0.52, cz, plinthW, plinthH*0.92, plinthD)
	b.vinyl.addBox(cx, baseY+footH+plinthH*0.08, cz, plinthW-0.016, plinthH*0.16, plinthD-0.016)

	// Machined aluminum platter + 12-inch vinyl LP record with crimson label.
	platterX := cx - 0.048
	platterZ := cz + 0.004
	mrcpAddPlatterAndLP(b, platterX, deckY, platterZ, 0.155, 0.150, djMode, rng)

	// S-shaped chrome/aluminum tonearm with counterweight and headshell resting on record.
	pivotX := cx + 0.148
	pivotZ := cz - 0.095
	tipX := platterX + 0.086
	tipY := deckY + 0.028
	tipZ := platterZ + 0.048
	mrcpAddSTonearm(b, pivotX, deckY, pivotZ, tipX, tipY, tipZ, 1.0)

	if djMode {
		// Technics SL-1200 style pitch fader slider on right side.
		faderX := cx + 0.186
		b.vinyl.addBox(faderX, deckY+0.002, cz+0.052, 0.026, 0.005, 0.125)
		b.aluminum.addBox(faderX, deckY+0.009, cz+0.044, 0.020, 0.012, 0.018)
		b.glow.addCylinderY(faderX-0.018, deckY, deckY+0.005, cz+0.052, 0.0035, 0.0035, 10, false, true)

		// Pop-up stylus target light turret at front-right.
		lampX := cx + 0.118
		lampZ := cz + 0.128
		b.aluminum.addCylinderY(lampX, deckY, deckY+0.032, lampZ, 0.011, 0.010, 14, true, true)
		b.glow.addCylinderY(lampX, deckY+0.026, deckY+0.038, lampZ, 0.007, 0.006, 12, false, true)

		// Front-left Start/Stop button, 33/45 RPM buttons, and rotary strobe power tower.
		b.aluminum.addBox(cx-0.175, deckY+0.006, cz+0.132, 0.042, 0.012, 0.030)
		b.aluminum.addBox(cx-0.128, deckY+0.004, cz+0.136, 0.018, 0.008, 0.014)
		b.aluminum.addBox(cx-0.104, deckY+0.004, cz+0.136, 0.018, 0.008, 0.014)
		b.vinyl.addCylinderY(cx-0.185, deckY, deckY+0.024, cz+0.088, 0.014, 0.013, 14, true, true)
		b.glow.addCylinderY(cx-0.185, deckY+0.024, deckY+0.029, cz+0.088, 0.006, 0.005, 12, false, true)
	} else {
		// Classic hi-fi speed selector dial (33/45 RPM) on front-left and brass badge.
		b.aluminum.addCylinderY(cx-0.178, deckY, deckY+0.014, cz+0.125, 0.016, 0.015, 18, true, true)
		b.brass.addCylinderY(cx-0.178, deckY+0.014, deckY+0.017, cz+0.125, 0.006, 0.005, 12, false, true)
		b.brass.addBox(cx+0.155, baseY+footH+plinthH*0.52, cz+plinthD*0.5+0.002, 0.048, 0.014, 0.004)
	}

	// Hinged clear tinted acrylic dust cover.
	if cover {
		hingeZ := cz - plinthD*0.5 + 0.008
		hingeY := deckY
		for _, hx := range []float64{cx - 0.145, cx + 0.145} {
			b.brass.addBox(hx, hingeY+0.008, hingeZ-0.006, 0.032, 0.020, 0.014)
		}
		rad := 0.0
		if coverOpen > 0 {
			rad = -45.0 * math.Pi / 180.0 * coverOpen
		}
		covW := plinthW - 0.006
		covD := plinthD - 0.010
		covH := 0.072
		wall := 0.004

		// Local coordinates relative to hingeZ (front is +covD).
		mrcpAddBoxRotX(b.acrylic, cx, covH-wall*0.5, covD*0.5, covW, wall, covD, hingeY, hingeZ, rad)
		mrcpAddBoxRotX(b.acrylic, cx, covH*0.5, wall*0.5, covW, covH, wall, hingeY, hingeZ, rad)
		mrcpAddBoxRotX(b.acrylic, cx, covH*0.5, covD-wall*0.5, covW, covH, wall, hingeY, hingeZ, rad)
		mrcpAddBoxRotX(b.acrylic, cx-covW*0.5+wall*0.5, covH*0.5, covD*0.5, wall, covH, covD-wall*2, hingeY, hingeZ, rad)
		mrcpAddBoxRotX(b.acrylic, cx+covW*0.5-wall*0.5, covH*0.5, covD*0.5, wall, covH, covD-wall*2, hingeY, hingeZ, rad)
	}
}

func mrcpAddPlatterAndLP(b *mrcpBuilders, px, deckY, pz, platterR, lpR float64, strobeDots bool, rng *mrcpRNG) {
	platterH := 0.019
	// Heavy machined aluminum platter with beveled skirt.
	b.aluminum.addCylinderY(px, deckY, deckY+platterH*0.85, pz, platterR, platterR*0.97, mrcpDefaultSegs, true, true)
	b.aluminum.addCylinderY(px, deckY+platterH*0.85, deckY+platterH, pz, platterR*0.97, platterR*0.95, mrcpDefaultSegs, false, true)

	// Strobe dot ring around beveled DJ platter rim.
	if strobeDots {
		dots := 28
		for i := 0; i < dots; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(dots)
			dx := px + math.Cos(a)*(platterR*0.992)
			dz := pz + math.Sin(a)*(platterR*0.992)
			b.vinyl.addCylinderY(dx, deckY+platterH*0.26, deckY+platterH*0.42, dz, 0.0032, 0.0032, 8, true, true)
			b.vinyl.addCylinderY(dx, deckY+platterH*0.54, deckY+platterH*0.66, dz, 0.0024, 0.0024, 8, true, true)
		}
	}

	// Thin rubber platter mat.
	matTop := deckY + platterH + 0.0025
	b.vinyl.addCylinderY(px, deckY+platterH, matTop, pz, lpR*0.98, lpR*0.98, mrcpDefaultSegs, false, true)

	// 12-inch glossy black vinyl LP record.
	lpTop := matTop + 0.0025
	b.vinyl.addCylinderY(px, matTop, lpTop, pz, lpR, lpR, mrcpDefaultSegs, false, true)

	// Subtle concentric groove rings on the vinyl surface.
	for _, frac := range []float64{0.96, 0.80, 0.64, 0.48} {
		rOuter := lpR * frac
		rInner := rOuter - 0.003
		b.vinyl.addDiscRingY(px, lpTop+0.0006, pz, rInner, rOuter, mrcpDefaultSegs)
	}

	// Colored center paper label with slight deterministic rotation feel.
	_ = rng.float64()
	labelR := lpR * 0.34
	b.label.addCylinderY(px, lpTop, lpTop+0.0012, pz, labelR, labelR, 24, false, true)
	b.brass.addDiscRingY(px, lpTop+0.0015, pz, labelR*0.76, labelR*0.84, 24)

	// Machined aluminum center spindle.
	b.aluminum.addCylinderY(px, lpTop, lpTop+0.015, pz, 0.0036, 0.0032, 12, false, true)
}

func mrcpAddSTonearm(b *mrcpBuilders, pivotX, deckY, pivotZ, tipX, tipY, tipZ, scale float64) {
	// Circular gimbal mounting base.
	b.vinyl.addCylinderY(pivotX, deckY, deckY+0.009*scale, pivotZ, 0.034*scale, 0.032*scale, 20, true, true)
	b.aluminum.addCylinderY(pivotX, deckY+0.009*scale, deckY+0.028*scale, pivotZ, 0.016*scale, 0.015*scale, 16, false, true)
	// Gimbal yoke housing.
	pivotY := deckY + 0.034*scale
	b.aluminum.addBox(pivotX, pivotY, pivotZ, 0.024*scale, 0.022*scale, 0.026*scale)

	// Rear counterweight cylinder behind pivot.
	dirX := tipX - pivotX
	dirZ := tipZ - pivotZ
	dist := math.Hypot(dirX, dirZ)
	if dist < 1e-6 {
		dist = 1
	}
	ux, uz := dirX/dist, dirZ/dist
	// Right perpendicular in XZ.
	rx, rz := -uz, ux

	cwStart := [3]float64{pivotX - ux*0.016*scale, pivotY, pivotZ - uz*0.016*scale}
	cwEnd := [3]float64{pivotX - ux*0.056*scale, pivotY, pivotZ - uz*0.056*scale}
	b.aluminum.addCylinderAxis(cwStart, cwEnd, 0.0042*scale, 0.0042*scale, 10, true, true)
	cwBodyStart := [3]float64{pivotX - ux*0.026*scale, pivotY, pivotZ - uz*0.026*scale}
	cwBodyEnd := [3]float64{pivotX - ux*0.050*scale, pivotY, pivotZ - uz*0.050*scale}
	b.aluminum.addCylinderAxis(cwBodyStart, cwBodyEnd, 0.013*scale, 0.013*scale, 16, true, true)

	// S-shaped chrome tonearm tube swept along 11 smooth waypoints from pivot to headshell.
	const steps = 10
	pts := make([][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		// Smooth S-curve lateral offset perpendicular to pivot->tip line.
		sLat := math.Sin(t*2.0*math.Pi) * 0.018 * scale * (1.0 - 0.15*t)
		px := pivotX + dirX*t + rx*sLat
		pz := pivotZ + dirZ*t + rz*sLat
		py := pivotY + (tipY-pivotY)*t + math.Sin(t*math.Pi)*0.004*scale
		pts[i] = [3]float64{px, py, pz}
	}
	b.aluminum.addTubePath(pts, 0.0038*scale, 10)

	// Headshell & cartridge angled at the tip over the LP grooves.
	headEnd := [3]float64{tipX + ux*0.024*scale, tipY - 0.003*scale, tipZ + uz*0.024*scale}
	b.vinyl.addCylinderAxis([3]float64{tipX, tipY, tipZ}, headEnd, 0.0075*scale, 0.0065*scale, 8, true, true)
	// Finger lift & brass stylus cartridge body.
	b.brass.addBox(tipX+ux*0.012*scale, tipY-0.006*scale, tipZ+uz*0.012*scale, 0.012*scale, 0.009*scale, 0.018*scale)

	// Tonearm rest post and cueing lever.
	restX := pivotX + ux*0.055*scale - rx*0.026*scale
	restZ := pivotZ + uz*0.055*scale - rz*0.026*scale
	b.vinyl.addCylinderY(restX, deckY, deckY+0.026*scale, restZ, 0.0045*scale, 0.004*scale, 10, true, true)
	b.brass.addCylinderAxis(
		[3]float64{pivotX - rx*0.022*scale, deckY + 0.018*scale, pivotZ - rz*0.022*scale},
		[3]float64{pivotX - rx*0.044*scale, deckY + 0.022*scale, pivotZ - rz*0.044*scale},
		0.0025*scale, 0.0025*scale, 8, true, true,
	)
}

func mrcpAddBookshelfSpeaker(b *mrcpBuilders, cx, baseY, cz, w, h, d float64) {
	b.plinth.addBox(cx, baseY+h*0.5, cz, w, h, d)
	b.grille.addBox(cx, baseY+h*0.5, cz+d*0.5+0.004, w-0.026, h-0.032, 0.008)
	// Woofer and tweeter rings slightly visible through front fascia.
	b.aluminum.addCylinderAxis(
		[3]float64{cx, baseY + h*0.36, cz + d*0.5 + 0.005},
		[3]float64{cx, baseY + h*0.36, cz + d*0.5 + 0.012},
		w*0.28, w*0.24, 18, true, true,
	)
	b.brass.addCylinderAxis(
		[3]float64{cx, baseY + h*0.74, cz + d*0.5 + 0.005},
		[3]float64{cx, baseY + h*0.74, cz + d*0.5 + 0.012},
		w*0.14, w*0.11, 14, true, true,
	)
}

func mrcpAddVinylSleevesRow(b *mrcpBuilders, minX, maxX, floorY, centerZ float64, count int, rng *mrcpRNG, overflow bool) {
	if count <= 0 || maxX <= minX {
		return
	}
	const (
		sleeveH = 0.315
		sleeveD = 0.315
		sleeveT = 0.009
	)
	span := maxX - minX
	step := span / float64(count+1)
	for i := 0; i < count; i++ {
		sx := minX + step*float64(i+1) + (rng.float64()-0.5)*step*0.18
		sz := centerZ + (rng.float64()-0.5)*0.018
		lift := 0.0
		if overflow && i%3 == 1 {
			lift = 0.022 + rng.float64()*0.028
		}
		colorIdx := (i + int(rng.nextUint64()%4)) % len(b.sleeves)
		sub := b.sleeves[colorIdx]
		// Slight lean around Z axis for natural lived-in look.
		lean := (rng.float64() - 0.5) * 0.14
		if overflow && i == count-1 {
			lean = 0.16
		}
		mrcpAddBoxRotZ(sub, sx, floorY+lift+sleeveH*0.5, sz, sleeveT, sleeveH, sleeveD, sx, floorY+lift, lean)
		// In crate mode, let one vinyl record peek out of the top of its sleeve.
		if overflow && i == count/2 {
			b.vinyl.addCylinderAxis(
				[3]float64{sx - 0.002, floorY + lift + sleeveH*0.86, sz},
				[3]float64{sx + 0.002, floorY + lift + sleeveH*0.86, sz},
				0.138, 0.138, 22, true, true,
			)
		}
	}
}

// -----------------------------------------------------------------------------
// Low-level procedural geometry helpers
// -----------------------------------------------------------------------------

func (m *mrcpSubmesh) addVertex(p, n [3]float64, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	nn := mrcpNormalize3(n)
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mrcpSubmesh) addQuad(p0, p1, p2, p3, n [3]float64) {
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, 1, 0)
	i2 := m.addVertex(p2, n, 1, 1)
	i3 := m.addVertex(p3, n, 0, 1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mrcpSubmesh) addBox(cx, cy, cz, w, h, d float64) {
	hx, hy, hz := w*0.5, h*0.5, d*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	// -Z back
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	// +X right
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	// -X left
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
	// +Y top
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	// -Y bottom
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
}

func mrcpRotatePointX(local [3]float64, pivotY, pivotZ, rad float64) [3]float64 {
	c, s := math.Cos(rad), math.Sin(rad)
	y := local[1]*c - local[2]*s
	z := local[1]*s + local[2]*c
	return [3]float64{local[0], pivotY + y, pivotZ + z}
}

func mrcpRotateNormalX(n [3]float64, rad float64) [3]float64 {
	c, s := math.Cos(rad), math.Sin(rad)
	return [3]float64{n[0], n[1]*c - n[2]*s, n[1]*s + n[2]*c}
}

func mrcpAddBoxRotX(m *mrcpSubmesh, lx, ly, lz, w, h, d, pivotY, pivotZ, rad float64) {
	hx, hy, hz := w*0.5, h*0.5, d*0.5
	x0, x1 := lx-hx, lx+hx
	y0, y1 := ly-hy, ly+hy
	z0, z1 := lz-hz, lz+hz

	xf := func(p [3]float64) [3]float64 {
		return mrcpRotatePointX(p, pivotY, pivotZ, rad)
	}
	nf := func(n [3]float64) [3]float64 {
		return mrcpRotateNormalX(n, rad)
	}

	m.addQuad(xf([3]float64{x0, y0, z1}), xf([3]float64{x1, y0, z1}), xf([3]float64{x1, y1, z1}), xf([3]float64{x0, y1, z1}), nf([3]float64{0, 0, 1}))
	m.addQuad(xf([3]float64{x1, y0, z0}), xf([3]float64{x0, y0, z0}), xf([3]float64{x0, y1, z0}), xf([3]float64{x1, y1, z0}), nf([3]float64{0, 0, -1}))
	m.addQuad(xf([3]float64{x1, y0, z1}), xf([3]float64{x1, y0, z0}), xf([3]float64{x1, y1, z0}), xf([3]float64{x1, y1, z1}), nf([3]float64{1, 0, 0}))
	m.addQuad(xf([3]float64{x0, y0, z0}), xf([3]float64{x0, y0, z1}), xf([3]float64{x0, y1, z1}), xf([3]float64{x0, y1, z0}), nf([3]float64{-1, 0, 0}))
	m.addQuad(xf([3]float64{x0, y1, z1}), xf([3]float64{x1, y1, z1}), xf([3]float64{x1, y1, z0}), xf([3]float64{x0, y1, z0}), nf([3]float64{0, 1, 0}))
	m.addQuad(xf([3]float64{x0, y0, z0}), xf([3]float64{x1, y0, z0}), xf([3]float64{x1, y0, z1}), xf([3]float64{x0, y0, z1}), nf([3]float64{0, -1, 0}))
}

func mrcpAddBoxRotZ(m *mrcpSubmesh, cx, cy, cz, w, h, d, pivotX, pivotY, rad float64) {
	hx, hy, hz := w*0.5, h*0.5, d*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz
	c, s := math.Cos(rad), math.Sin(rad)

	xf := func(p [3]float64) [3]float64 {
		dx := p[0] - pivotX
		dy := p[1] - pivotY
		return [3]float64{pivotX + dx*c - dy*s, pivotY + dx*s + dy*c, p[2]}
	}
	nf := func(n [3]float64) [3]float64 {
		return [3]float64{n[0]*c - n[1]*s, n[0]*s + n[1]*c, n[2]}
	}

	m.addQuad(xf([3]float64{x0, y0, z1}), xf([3]float64{x1, y0, z1}), xf([3]float64{x1, y1, z1}), xf([3]float64{x0, y1, z1}), nf([3]float64{0, 0, 1}))
	m.addQuad(xf([3]float64{x1, y0, z0}), xf([3]float64{x0, y0, z0}), xf([3]float64{x0, y1, z0}), xf([3]float64{x1, y1, z0}), nf([3]float64{0, 0, -1}))
	m.addQuad(xf([3]float64{x1, y0, z1}), xf([3]float64{x1, y0, z0}), xf([3]float64{x1, y1, z0}), xf([3]float64{x1, y1, z1}), nf([3]float64{1, 0, 0}))
	m.addQuad(xf([3]float64{x0, y0, z0}), xf([3]float64{x0, y0, z1}), xf([3]float64{x0, y1, z1}), xf([3]float64{x0, y1, z0}), nf([3]float64{-1, 0, 0}))
	m.addQuad(xf([3]float64{x0, y1, z1}), xf([3]float64{x1, y1, z1}), xf([3]float64{x1, y1, z0}), xf([3]float64{x0, y1, z0}), nf([3]float64{0, 1, 0}))
	m.addQuad(xf([3]float64{x0, y0, z0}), xf([3]float64{x1, y0, z0}), xf([3]float64{x1, y0, z1}), xf([3]float64{x0, y0, z1}), nf([3]float64{0, -1, 0}))
}

func (m *mrcpSubmesh) addCylinderY(cx, y0, y1, cz, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 6 {
		segs = 6
	}
	h := y1 - y0
	if math.Abs(h) < 1e-9 {
		return
	}
	slopeY := (r0 - r1) / h

	botIdx := make([]uint32, segs+1)
	topIdx := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := 2.0 * math.Pi * u
		ca, sa := math.Cos(a), math.Sin(a)
		n := [3]float64{ca, slopeY, sa}
		botIdx[i] = m.addVertex([3]float64{cx + r0*ca, y0, cz + r0*sa}, n, u, 0)
		topIdx[i] = m.addVertex([3]float64{cx + r1*ca, y1, cz + r1*sa}, n, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.indices = append(m.indices,
			botIdx[i], topIdx[i], topIdx[i+1],
			botIdx[i], topIdx[i+1], botIdx[i+1],
		)
	}

	if capTop && r1 > 1e-9 {
		cIdx := m.addVertex([3]float64{cx, y1, cz}, [3]float64{0, 1, 0}, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex([3]float64{cx + r1*ca, y1, cz + r1*sa}, [3]float64{0, 1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ring[i+1], ring[i])
		}
	}

	if capBot && r0 > 1e-9 {
		cIdx := m.addVertex([3]float64{cx, y0, cz}, [3]float64{0, -1, 0}, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex([3]float64{cx + r0*ca, y0, cz + r0*sa}, [3]float64{0, -1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ring[i], ring[i+1])
		}
	}
}

func (m *mrcpSubmesh) addConeY(cx, y0, y1, cz, r0, r1 float64, segs int) {
	m.addCylinderY(cx, y0, y1, cz, r0, r1, segs, true, true)
}

func (m *mrcpSubmesh) addDiscRingY(cx, y, cz, rInner, rOuter float64, segs int) {
	if segs < 6 || rOuter <= rInner {
		return
	}
	inRing := make([]uint32, segs+1)
	outRing := make([]uint32, segs+1)
	n := [3]float64{0, 1, 0}
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := 2.0 * math.Pi * u
		ca, sa := math.Cos(a), math.Sin(a)
		inRing[i] = m.addVertex([3]float64{cx + rInner*ca, y, cz + rInner*sa}, n, u, 0)
		outRing[i] = m.addVertex([3]float64{cx + rOuter*ca, y, cz + rOuter*sa}, n, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.indices = append(m.indices,
			inRing[i], outRing[i+1], outRing[i],
			inRing[i], inRing[i+1], outRing[i+1],
		)
	}
}

func (m *mrcpSubmesh) addCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	axis := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	length := mrcpLen3(axis)
	if length < 1e-9 {
		return
	}
	fwd := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	right, up := mrcpOrthoBasis(fwd)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := 2.0 * math.Pi * u
		ca, sa := math.Cos(a), math.Sin(a)
		rad := [3]float64{
			right[0]*ca + up[0]*sa,
			right[1]*ca + up[1]*sa,
			right[2]*ca + up[2]*sa,
		}
		v0 := [3]float64{p0[0] + rad[0]*r0, p0[1] + rad[1]*r0, p0[2] + rad[2]*r0}
		v1 := [3]float64{p1[0] + rad[0]*r1, p1[1] + rad[1]*r1, p1[2] + rad[2]*r1}
		ring0[i] = m.addVertex(v0, rad, u, 0)
		ring1[i] = m.addVertex(v1, rad, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.indices = append(m.indices,
			ring0[i], ring1[i+1], ring1[i],
			ring0[i], ring0[i+1], ring1[i+1],
		)
	}

	if cap0 && r0 > 1e-9 {
		n0 := [3]float64{-fwd[0], -fwd[1], -fwd[2]}
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		cr := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			v := [3]float64{
				p0[0] + (right[0]*ca+up[0]*sa)*r0,
				p0[1] + (right[1]*ca+up[1]*sa)*r0,
				p0[2] + (right[2]*ca+up[2]*sa)*r0,
			}
			cr[i] = m.addVertex(v, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, c0, cr[i+1], cr[i])
		}
	}

	if cap1 && r1 > 1e-9 {
		c1 := m.addVertex(p1, fwd, 0.5, 0.5)
		cr := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			v := [3]float64{
				p1[0] + (right[0]*ca+up[0]*sa)*r1,
				p1[1] + (right[1]*ca+up[1]*sa)*r1,
				p1[2] + (right[2]*ca+up[2]*sa)*r1,
			}
			cr[i] = m.addVertex(v, fwd, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, c1, cr[i], cr[i+1])
		}
	}
}

func (m *mrcpSubmesh) addTubePath(pts [][3]float64, radius float64, segs int) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		m.addCylinderAxis(pts[i], pts[i+1], radius, radius, segs, i == 0, i == len(pts)-2)
	}
}

// -----------------------------------------------------------------------------
// Math, color, RNG, and atomic file helpers
// -----------------------------------------------------------------------------

func mrcpLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mrcpNormalize3(v [3]float64) [3]float64 {
	l := mrcpLen3(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mrcpCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mrcpOrthoBasis(fwd [3]float64) (right, up [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(fwd[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right = mrcpNormalize3(mrcpCross3(ref, fwd))
	up = mrcpNormalize3(mrcpCross3(fwd, right))
	return right, up
}

func mrcpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mrcpSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mrcpLinearRGBA(r, g, b, a float64) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(mrcpSRGBToLinear(r)),
		Y: float32(mrcpSRGBToLinear(g)),
		Z: float32(mrcpSRGBToLinear(b)),
		W: float32(a),
	}
}

type mrcpRNG struct {
	state uint64
}

func mrcpNewRNG(seed int64) *mrcpRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mrcpRNG{state: s}
}

func (r *mrcpRNG) nextUint64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mrcpRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(1<<53)
}

func mrcpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshrecordplayer-*.tmp")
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
