package meshpo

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
	mbldrDefaultStyle = "pub"
	mbldrDefaultSeed  = int64(1)
	mbldrMinDim       = 0.5
	mbldrMaxDim       = 10.0
	mbldrCylSegs      = 16
	mbldrSphereSegs   = 14
	mbldrSphereRings  = 10
)

// mbldrCommand builds the pub, tournament-snooker and chrome-modern styles of kiln gen mesh pooltable, the models kiln gen mesh billiard made before it was merged into pooltable.
var mbldrCommand = &clikit.Command{
	Name:   "meshpooltable",
	Define: mbldrDefine,
}

type mbldrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Balls  bool
	Cues   bool
	Rack   bool
	Seed   int64
}

type mbldrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Balls     bool       `json:"balls"`
	Cues      bool       `json:"cues"`
	Rack      bool       `json:"rack"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbldrResult struct {
	clikit.Result
	mbldrReport
}

func mbldrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		balls   bool
		cues    bool
		rack    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbldrDefaultStyle, "billiard table `style`: pub, snooker, or modern")
	fs.Float64Var(&width, "width", 0, "overall table `width` along X in meters (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "overall table `depth` along Z in meters (0 = style default)")
	fs.Float64Var(&height, "height", 0, "overall table `height` along Y in meters (0 = style default)")
	fs.BoolVar(&balls, "balls", true, "include racked billiard or snooker balls and cue ball on the felt")
	fs.BoolVar(&cues, "cues", true, "include resting wooden cue sticks, chalk cube, and snooker rest")
	fs.BoolVar(&rack, "rack", true, "include triangle ball rack")
	fs.Int64Var(&seed, "seed", mbldrDefaultSeed, "deterministic PRNG `seed` for subtle ball and cue placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pooltable takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pooltable needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mbldrValidStyle(style) {
			return clikit.Usagef("-style must be pub, snooker, or modern, got %q", style)
		}

		if err := mbldrValidateDim("-width", width); err != nil {
			return err
		}
		if err := mbldrValidateDim("-depth", depth); err != nil {
			return err
		}
		if err := mbldrValidateDim("-height", height); err != nil {
			return err
		}

		opts := mbldrOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Balls:  balls,
			Cues:   cues,
			Rack:   rack,
			Seed:   seed,
		}

		rep, err := mbldrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbldrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpooltable"},
			mbldrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, balls=%t, cues=%t, rack=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Balls, rep.Cues, rep.Rack, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbldrValidStyle(style string) bool {
	switch style {
	case "pub", "snooker", "modern":
		return true
	default:
		return false
	}
}

func mbldrValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return clikit.Usagef("%s must be finite and >= 0, got %v", name, v)
	}
	if v > 0 && (v < mbldrMinDim || v > mbldrMaxDim) {
		return clikit.Usagef("%s must be 0 or in [%v, %v], got %v", name, mbldrMinDim, mbldrMaxDim, v)
	}
	return nil
}

func mbldrDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "snooker":
		return 3.66, 1.88, 0.86
	case "modern":
		return 2.84, 1.57, 0.81
	default:
		return 2.44, 1.37, 0.81
	}
}

func mbldrResolveOptions(opts mbldrOptions) (mbldrOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbldrDefaultStyle
	}
	if !mbldrValidStyle(style) {
		return opts, fmt.Errorf("gen mesh pooltable: unsupported style %q", opts.Style)
	}
	dw, dd, dh := mbldrDefaultDims(style)
	if opts.Width <= 0 {
		opts.Width = dw
	}
	if opts.Depth <= 0 {
		opts.Depth = dd
	}
	if opts.Height <= 0 {
		opts.Height = dh
	}
	if opts.Width < mbldrMinDim || opts.Width > mbldrMaxDim ||
		opts.Depth < mbldrMinDim || opts.Depth > mbldrMaxDim ||
		opts.Height < mbldrMinDim || opts.Height > mbldrMaxDim {
		return opts, fmt.Errorf("gen mesh pooltable: dimensions out of range (%.2fx%.2fx%.2f)", opts.Width, opts.Depth, opts.Height)
	}
	opts.Style = style
	return opts, nil
}

// ---------------------------------------------------------------------------
// Submesh & Material Containers
// ---------------------------------------------------------------------------

type mbldrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbldrMats struct {
	wood       *mbldrSubmesh
	felt       *mbldrSubmesh
	metal      *mbldrSubmesh
	leather    *mbldrSubmesh
	cueWood    *mbldrSubmesh
	ballWhite  *mbldrSubmesh
	ballBlack  *mbldrSubmesh
	ballRed    *mbldrSubmesh
	ballYellow *mbldrSubmesh
	ballBlue   *mbldrSubmesh
	ballGreen  *mbldrSubmesh
	ballAccent *mbldrSubmesh
	accentGlow *mbldrSubmesh
}

func mbldrNewMats() *mbldrMats {
	return &mbldrMats{
		wood:       &mbldrSubmesh{},
		felt:       &mbldrSubmesh{},
		metal:      &mbldrSubmesh{},
		leather:    &mbldrSubmesh{},
		cueWood:    &mbldrSubmesh{},
		ballWhite:  &mbldrSubmesh{},
		ballBlack:  &mbldrSubmesh{},
		ballRed:    &mbldrSubmesh{},
		ballYellow: &mbldrSubmesh{},
		ballBlue:   &mbldrSubmesh{},
		ballGreen:  &mbldrSubmesh{},
		ballAccent: &mbldrSubmesh{},
		accentGlow: &mbldrSubmesh{},
	}
}

func (m *mbldrMats) all() []*mbldrSubmesh {
	return []*mbldrSubmesh{
		m.wood, m.felt, m.metal, m.leather, m.cueWood,
		m.ballWhite, m.ballBlack, m.ballRed, m.ballYellow,
		m.ballBlue, m.ballGreen, m.ballAccent, m.accentGlow,
	}
}

type mbldrPalette struct {
	woodColor  math3d.Vec4
	woodRough  float32
	woodMetal  float32
	feltColor  math3d.Vec4
	metalColor math3d.Vec4
	metalRough float32
	metalMetal float32
	leatherCol math3d.Vec4
	cueWoodCol math3d.Vec4
	accentCol  math3d.Vec4
	glowCol    math3d.Vec4
	glowEmis   math3d.Vec3
}

func mbldrBuildPalette(style string) mbldrPalette {
	p := mbldrPalette{
		woodColor:  mbldrSRGBVec4(0.24, 0.11, 0.06),
		woodRough:  0.34,
		woodMetal:  0.04,
		feltColor:  mbldrSRGBVec4(0.08, 0.36, 0.18),
		metalColor: mbldrSRGBVec4(0.76, 0.60, 0.25),
		metalRough: 0.26,
		metalMetal: 0.88,
		leatherCol: mbldrSRGBVec4(0.14, 0.09, 0.07),
		cueWoodCol: mbldrSRGBVec4(0.78, 0.63, 0.42),
		accentCol:  mbldrSRGBVec4(0.88, 0.38, 0.10),
		glowCol:    mbldrSRGBVec4(0.82, 0.92, 1.00),
		glowEmis:   math3d.Vec3{X: 0.35, Y: 0.55, Z: 0.85},
	}

	switch style {
	case "snooker":
		p.woodColor = mbldrSRGBVec4(0.28, 0.10, 0.05)
		p.woodRough = 0.28
		p.feltColor = mbldrSRGBVec4(0.06, 0.40, 0.17)
		p.metalColor = mbldrSRGBVec4(0.82, 0.66, 0.26)
		p.metalRough = 0.22
		p.leatherCol = mbldrSRGBVec4(0.18, 0.10, 0.06)
		p.cueWoodCol = mbldrSRGBVec4(0.82, 0.70, 0.48)
		p.accentCol = mbldrSRGBVec4(0.90, 0.46, 0.58) // snooker pink ball
	case "modern":
		p.woodColor = mbldrSRGBVec4(0.10, 0.11, 0.13)
		p.woodRough = 0.40
		p.woodMetal = 0.18
		p.feltColor = mbldrSRGBVec4(0.08, 0.34, 0.66)  // electric tournament blue
		p.metalColor = mbldrSRGBVec4(0.78, 0.81, 0.85) // brushed steel / chrome
		p.metalRough = 0.20
		p.metalMetal = 0.92
		p.leatherCol = mbldrSRGBVec4(0.11, 0.12, 0.14)
		p.cueWoodCol = mbldrSRGBVec4(0.74, 0.62, 0.45)
		p.accentCol = mbldrSRGBVec4(0.90, 0.36, 0.08)
	}
	return p
}

// ---------------------------------------------------------------------------
// Top-level Builder & GLB Writer
// ---------------------------------------------------------------------------

func mbldrBuildModel(opts mbldrOptions) (*scenemodel.Built, mbldrReport, error) {
	resolved, err := mbldrResolveOptions(opts)
	if err != nil {
		return nil, mbldrReport{}, err
	}

	m := mbldrNewMats()
	rng := mbldrNewRNG(resolved.Seed)

	switch resolved.Style {
	case "pub":
		mbldrBuildPub(resolved, rng, m)
	case "snooker":
		mbldrBuildSnooker(resolved, rng, m)
	case "modern":
		mbldrBuildModern(resolved, rng, m)
	}

	mbldrGround(m.all())

	pal := mbldrBuildPalette(resolved.Style)
	matDefs := []struct {
		sub *mbldrSubmesh
		mat scenemodel.Material
	}{
		{
			sub: m.wood,
			mat: scenemodel.Material{
				Name:      "billiard_wood",
				BaseColor: pal.woodColor,
				Roughness: pal.woodRough,
				Metallic:  pal.woodMetal,
			},
		},
		{
			sub: m.felt,
			mat: scenemodel.Material{
				Name:      "billiard_felt",
				BaseColor: pal.feltColor,
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			sub: m.metal,
			mat: scenemodel.Material{
				Name:      "billiard_metal",
				BaseColor: pal.metalColor,
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			sub: m.leather,
			mat: scenemodel.Material{
				Name:      "billiard_leather",
				BaseColor: pal.leatherCol,
				Roughness: 0.68,
				Metallic:  0.02,
			},
		},
		{
			sub: m.cueWood,
			mat: scenemodel.Material{
				Name:      "billiard_cue_wood",
				BaseColor: pal.cueWoodCol,
				Roughness: 0.32,
				Metallic:  0.02,
			},
		},
		{
			sub: m.ballWhite,
			mat: scenemodel.Material{
				Name:      "billiard_ball_white",
				BaseColor: mbldrSRGBVec4(0.95, 0.94, 0.88),
				Roughness: 0.10,
				Metallic:  0.02,
			},
		},
		{
			sub: m.ballBlack,
			mat: scenemodel.Material{
				Name:      "billiard_ball_black",
				BaseColor: mbldrSRGBVec4(0.05, 0.05, 0.06),
				Roughness: 0.10,
				Metallic:  0.02,
			},
		},
		{
			sub: m.ballRed,
			mat: scenemodel.Material{
				Name:      "billiard_ball_red",
				BaseColor: mbldrSRGBVec4(0.76, 0.09, 0.08),
				Roughness: 0.10,
				Metallic:  0.02,
			},
		},
		{
			sub: m.ballYellow,
			mat: scenemodel.Material{
				Name:      "billiard_ball_yellow",
				BaseColor: mbldrSRGBVec4(0.92, 0.74, 0.10),
				Roughness: 0.10,
				Metallic:  0.02,
			},
		},
		{
			sub: m.ballBlue,
			mat: scenemodel.Material{
				Name:      "billiard_ball_blue",
				BaseColor: mbldrSRGBVec4(0.12, 0.32, 0.78),
				Roughness: 0.14,
				Metallic:  0.02,
			},
		},
		{
			sub: m.ballGreen,
			mat: scenemodel.Material{
				Name:      "billiard_ball_green",
				BaseColor: mbldrSRGBVec4(0.10, 0.46, 0.22),
				Roughness: 0.10,
				Metallic:  0.02,
			},
		},
		{
			sub: m.ballAccent,
			mat: scenemodel.Material{
				Name:      "billiard_ball_accent",
				BaseColor: pal.accentCol,
				Roughness: 0.10,
				Metallic:  0.02,
			},
		},
		{
			sub: m.accentGlow,
			mat: scenemodel.Material{
				Name:      "billiard_accent_glow",
				BaseColor: pal.glowCol,
				Roughness: 0.25,
				Metallic:  0.10,
				Emissive:  pal.glowEmis,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sub.positions,
				Normals:   md.sub.normals,
				UVs:       md.sub.uvs,
				Indices:   authorwinding.WithArea(md.sub.positions, md.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("billiard_" + resolved.Style)
	if err := root.AddChild(node); err != nil {
		return nil, mbldrReport{}, fmt.Errorf("gen mesh pooltable: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"billiard_" + resolved.Style: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "billiard_" + resolved.Style,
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

	rep := mbldrReport{
		Style:     resolved.Style,
		Width:     resolved.Width,
		Depth:     resolved.Depth,
		Height:    resolved.Height,
		Balls:     resolved.Balls,
		Cues:      resolved.Cues,
		Rack:      resolved.Rack,
		Seed:      resolved.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbldrCleanVec3(bMin),
		BoundsMax: mbldrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbldrWriteGLB(outPath string, opts mbldrOptions) (mbldrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbldrReport{}, errors.New("gen mesh pooltable: output path is required")
	}
	built, rep, err := mbldrBuildModel(opts)
	if err != nil {
		return mbldrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbldrReport{}, fmt.Errorf("gen mesh pooltable: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbldrReport{}, fmt.Errorf("gen mesh pooltable: mkdir: %w", err)
	}
	if err := mbldrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbldrReport{}, fmt.Errorf("gen mesh pooltable: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Shared Table Layout Metrics
// ---------------------------------------------------------------------------

type mbldrTableSpec struct {
	w, d, h   float64
	railW     float64 // wooden top rail width
	cushW     float64 // rubber cushion nose depth
	railH     float64 // height of rail top above felt bed
	feltY     float64 // Y height of playing felt surface
	apronH    float64 // vertical cabinet apron height below rail
	pocketR   float64 // corner pocket opening radius
	sidePR    float64 // side pocket opening radius
	playHalfX float64 // playable felt half-length (inside cushions)
	playHalfZ float64 // playable felt half-width (inside cushions)
}

func mbldrComputeSpec(w, d, h, railFrac, apronFrac, pocketFrac float64) mbldrTableSpec {
	minSpan := math.Min(w, d)
	railW := math.Max(0.06, minSpan*railFrac)
	cushW := railW * 0.34
	railH := math.Max(0.032, h*0.052)
	feltY := h - railH
	apronH := math.Max(0.12, h*apronFrac)
	pocketR := math.Max(0.042, minSpan*pocketFrac)
	sidePR := pocketR * 0.92
	playHalfX := w*0.5 - railW - cushW
	playHalfZ := d*0.5 - railW - cushW
	return mbldrTableSpec{
		w: w, d: d, h: h,
		railW: railW, cushW: cushW, railH: railH,
		feltY: feltY, apronH: apronH,
		pocketR: pocketR, sidePR: sidePR,
		playHalfX: playHalfX, playHalfZ: playHalfZ,
	}
}

// ---------------------------------------------------------------------------
// Style 1: pub — Classic Barroom Coin-Op 8-Ball Pool Table
// ---------------------------------------------------------------------------

func mbldrBuildPub(opts mbldrOptions, rng *mbldrRNG, m *mbldrMats) {
	sp := mbldrComputeSpec(opts.Width, opts.Depth, opts.Height, 0.095, 0.29, 0.045)
	hw, hd := sp.w*0.5, sp.d*0.5
	apronBottom := sp.feltY - sp.apronH
	apronW := sp.w - sp.railW*0.7
	apronD := sp.d - sp.railW*0.7

	// Main dark mahogany coin-op cabinet body & stepped lower trim.
	mbldrAddUnderFelt(m.wood, sp, apronW, sp.apronH, apronD)
	mbldrAddBox(m.wood, 0, apronBottom+0.015, 0, apronW+0.025, 0.030, apronD+0.025)
	mbldrAddUnderFelt(m.wood, sp, apronW+0.03, 0.030, apronD+0.03)

	// Recessed dark side decorative panels on long aprons.
	for _, sz := range []float64{-1, 1} {
		pz := sz * (apronD*0.5 + 0.008)
		mbldrAddBox(m.wood, -apronW*0.26, apronBottom+sp.apronH*0.52, pz, apronW*0.34, sp.apronH*0.52, 0.016)
		mbldrAddBox(m.wood, apronW*0.26, apronBottom+sp.apronH*0.52, pz, apronW*0.34, sp.apronH*0.52, 0.016)
		// Brass accent strips bordering apron.
		mbldrAddBox(m.metal, 0, apronBottom+0.035, sz*(apronD*0.5+0.015), apronW*0.92, 0.012, 0.008)
	}

	// Coin-op push chute faceplate & recessed ball-return tray on front (+Z) apron.
	frontZ := apronD * 0.5
	// Coin mechanism plate on right-front.
	mbldrAddBox(m.metal, apronW*0.28, apronBottom+sp.apronH*0.54, frontZ+0.014, 0.16, 0.12, 0.018)
	mbldrAddBox(m.leather, apronW*0.28, apronBottom+sp.apronH*0.56, frontZ+0.025, 0.09, 0.026, 0.010)
	// Push bar handle.
	mbldrAddBox(m.metal, apronW*0.28, apronBottom+sp.apronH*0.47, frontZ+0.032, 0.065, 0.022, 0.020)

	// Recessed ball-return tray on left-front.
	trayW := math.Min(0.46, apronW*0.26)
	trayH := math.Min(0.11, sp.apronH*0.48)
	trayX := -apronW * 0.22
	trayY := apronBottom + trayH*0.62
	mbldrAddBox(m.metal, trayX, trayY, frontZ+0.012, trayW+0.03, trayH+0.024, 0.014)
	mbldrAddBox(m.leather, trayX, trayY, frontZ+0.016, trayW, trayH, 0.018)
	// Return balls resting inside tray lip.
	retR := math.Min(0.026, trayH*0.28)
	retMats := []*mbldrSubmesh{m.ballRed, m.ballYellow, m.ballBlue, m.ballAccent}
	for i, bm := range retMats {
		bx := trayX - trayW*0.30 + float64(i)*(retR*2.2)
		mbldrAddUVSphere(bm, bx, trayY-trayH*0.18+retR, frontZ+0.022, retR, 10, 8)
	}

	// Four chunky tapered pub pedestal legs with brass leveling feet & cross-stretcher.
	legH := apronBottom
	legInsetX := apronW*0.5 - 0.16
	legInsetZ := apronD*0.5 - 0.14
	legTopR := math.Min(0.085, sp.d*0.065)
	legBotR := legTopR * 0.68
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*legInsetX, sz*legInsetZ
			// Brass leveling foot pad.
			mbldrAddCylinder(m.metal, lx, 0, lz, legBotR*1.08, legBotR*0.98, 0.028, mbldrCylSegs)
			// Tapered hardwood leg column.
			mbldrAddCylinder(m.wood, lx, 0.028, lz, legBotR*0.92, legTopR, legH-0.028, mbldrCylSegs)
			// Brass upper collar band.
			mbldrAddCylinder(m.metal, lx, legH-0.05, lz, legTopR*1.04, legTopR*1.04, 0.032, mbldrCylSegs)
		}
	}
	// Cross-stretcher rails for structural stability.
	stretcherY := legH * 0.28
	mbldrAddBox(m.wood, -legInsetX, stretcherY, 0, 0.06, 0.06, legInsetZ*2.0)
	mbldrAddBox(m.wood, legInsetX, stretcherY, 0, 0.06, 0.06, legInsetZ*2.0)
	mbldrAddBox(m.wood, 0, stretcherY, 0, legInsetX*2.0, 0.055, 0.07)

	// Playing bed, cushioned rails, diamond sights, and 6 leather-and-brass pockets.
	mbldrBuildPlayfieldAndRails(sp, m, true, false)
	mbldrBuildSixPockets(sp, m, "pub")

	// Props: 15-ball 8-ball triangle, white cue ball, triangle rack, chalk, twin cues.
	if opts.Balls {
		mbldrBuildPoolBalls(sp, rng, m, opts.Rack, m.cueWood)
	} else if opts.Rack {
		mbldrBuildTriangleRack(sp, m.cueWood, sp.playHalfX*0.42, 0, 0.0285)
	}
	if opts.Cues {
		mbldrBuildChalkCube(m.ballBlue, m.ballWhite, -hw+sp.railW*0.48, sp.h, hd-sp.railW*0.48, 0.024)
		mbldrBuildRestingCues(sp, rng, m, false)
	}
}

// ---------------------------------------------------------------------------
// Style 2: snooker — Victorian Carved 6-Legged Championship Snooker Table
// ---------------------------------------------------------------------------

func mbldrBuildSnooker(opts mbldrOptions, rng *mbldrRNG, m *mbldrMats) {
	sp := mbldrComputeSpec(opts.Width, opts.Depth, opts.Height, 0.075, 0.24, 0.034)
	hw, hd := sp.w*0.5, sp.d*0.5
	apronBottom := sp.feltY - sp.apronH
	apronW := sp.w - sp.railW*0.75
	apronD := sp.d - sp.railW*0.75

	// Deep Victorian mahogany apron frame with stepped upper/lower moldings.
	mbldrAddUnderFelt(m.wood, sp, apronW, sp.apronH, apronD)
	mbldrAddBox(m.wood, 0, apronBottom+0.018, 0, apronW+0.036, 0.036, apronD+0.036)
	mbldrAddUnderFelt(m.wood, sp, apronW+0.044, 0.036, apronD+0.044)

	// Carved raised-panel moldings along both long aprons (4 panels per side) & short aprons (2 panels).
	for _, sz := range []float64{-1, 1} {
		pz := sz * (apronD*0.5 + 0.010)
		for i := 0; i < 4; i++ {
			px := -apronW*0.36 + float64(i)*(apronW*0.24)
			mbldrAddBox(m.wood, px, apronBottom+sp.apronH*0.52, pz, apronW*0.18, sp.apronH*0.46, 0.018)
			mbldrAddBox(m.metal, px, apronBottom+sp.apronH*0.52, sz*(apronD*0.5+0.020), 0.036, 0.022, 0.008)
		}
	}
	for _, sx := range []float64{-1, 1} {
		px := sx * (apronW*0.5 + 0.010)
		for _, sz := range []float64{-0.24, 0.24} {
			mbldrAddBox(m.wood, px, apronBottom+sp.apronH*0.52, sz*apronD, 0.018, sp.apronH*0.46, apronD*0.34)
		}
	}

	// 6 grand turned Victorian mahogany legs (3 per long side) using multi-profile lathe.
	legH := apronBottom
	legXs := []float64{-apronW*0.5 + 0.20, 0, apronW*0.5 - 0.20}
	legZs := []float64{-apronD*0.5 + 0.16, apronD*0.5 - 0.16}
	maxLegR := math.Min(0.095, sp.d*0.052)

	// Lathe profile: foot caster -> plinth -> urn bulge -> neck -> upper baluster -> capital.
	legProfile := [][2]float64{
		{maxLegR * 0.52, 0.025},
		{maxLegR * 0.64, 0.06},
		{maxLegR * 0.56, 0.11},
		{maxLegR * 0.92, 0.24},
		{maxLegR * 1.00, 0.34},
		{maxLegR * 0.68, 0.46},
		{maxLegR * 0.58, 0.54},
		{maxLegR * 0.88, 0.68},
		{maxLegR * 0.96, 0.80},
		{maxLegR * 0.78, 0.90},
		{maxLegR * 0.94, 1.00},
	}
	for _, lx := range legXs {
		for _, lz := range legZs {
			// Brass leveling foot.
			mbldrAddCylinder(m.metal, lx, 0, lz, maxLegR*0.60, maxLegR*0.54, 0.028, mbldrCylSegs)
			// Turned mahogany leg shaft.
			pts := make([][2]float64, len(legProfile))
			for i, p := range legProfile {
				pts[i] = [2]float64{p[0], 0.025 + p[1]*(legH-0.025)}
			}
			mbldrAddLathe(m.wood, lx, lz, pts, mbldrCylSegs)
			// Carved square capital block meeting the apron.
			mbldrAddBox(m.wood, lx, legH-0.04, lz, maxLegR*2.05, 0.08, maxLegR*2.05)
		}
	}

	// Playing bed, cushioned rails, subtle baulk line & "D" marking, and 6 Victorian brass pocket irons + drop nets.
	mbldrBuildPlayfieldAndRails(sp, m, true, true)
	mbldrBuildSixPockets(sp, m, "snooker")

	// Props: 15 red balls + 6 colors + cue ball, optional triangle rack, cues, chalk, and brass spider rest.
	if opts.Balls {
		mbldrBuildSnookerBalls(sp, rng, m, opts.Rack)
	} else if opts.Rack {
		mbldrBuildTriangleRack(sp, m.cueWood, sp.playHalfX*0.48, 0, 0.0262)
	}
	if opts.Cues {
		mbldrBuildChalkCube(m.ballGreen, m.ballWhite, -hw+sp.railW*0.46, sp.h, -hd+sp.railW*0.46, 0.023)
		mbldrBuildChalkCube(m.ballBlue, m.ballWhite, hw-sp.railW*0.46, sp.h, hd-sp.railW*0.46, 0.023)
		mbldrBuildRestingCues(sp, rng, m, true)
		mbldrBuildBrassSpiderRest(sp, m)
	}
}

// ---------------------------------------------------------------------------
// Style 3: modern — Sleek Tournament Brushed-Steel & Matte-Black Pedestal Table
// ---------------------------------------------------------------------------

func mbldrBuildModern(opts mbldrOptions, rng *mbldrRNG, m *mbldrMats) {
	sp := mbldrComputeSpec(opts.Width, opts.Depth, opts.Height, 0.088, 0.20, 0.044)
	hw, hd := sp.w*0.5, sp.d*0.5
	apronBottom := sp.feltY - sp.apronH
	apronW := sp.w - sp.railW*0.55
	apronD := sp.d - sp.railW*0.55

	// Sleek matte-black beveled chassis apron.
	mbldrAddUnderFelt(m.wood, sp, apronW, sp.apronH, apronD)
	// Brushed-steel perimeter trim channel around apron mid-line.
	mbldrAddBox(m.metal, 0, apronBottom+sp.apronH*0.36, 0, apronW+0.016, 0.022, apronD+0.016)
	// Subtle cool-white under-apron LED accent strip.
	mbldrAddBox(m.accentGlow, 0, apronBottom-0.008, 0, apronW*0.82, 0.012, apronD*0.82)

	// Flush ball-return slot on head (-X) apron.
	mbldrAddBox(m.metal, -apronW*0.5-0.008, apronBottom+sp.apronH*0.44, 0, 0.016, 0.075, 0.34)
	mbldrAddBox(m.leather, -apronW*0.5-0.012, apronBottom+sp.apronH*0.44, 0, 0.012, 0.056, 0.30)

	// Architectural twin angled pedestal legs + brushed-steel central spine beam.
	pedH := apronBottom
	pedX := apronW * 0.28
	pedSpanZ := apronD * 0.72
	// Floor base skids with brushed chrome pads.
	for _, sx := range []float64{-1, 1} {
		px := sx * pedX
		// Matte-black horizontal base runner.
		mbldrAddBox(m.wood, px, 0.032, 0, 0.16, 0.040, pedSpanZ)
		// Chrome leveling pads at ends.
		for _, sz := range []float64{-1, 1} {
			mbldrAddCylinder(m.metal, px, 0, sz*(pedSpanZ*0.42), 0.042, 0.042, 0.016, mbldrCylSegs)
		}
		// Twin angled V-struts rising from base runner to apron chassis.
		for _, sz := range []float64{-1, 1} {
			p0 := mbldrV3(px, 0.045, sz*pedSpanZ*0.38)
			p1 := mbldrV3(px*1.12, pedH, sz*pedSpanZ*0.22)
			mbldrAddStrut(m.wood, p0, p1, 0.11, 0.085)
			// Brushed-steel inner accent strip along strut.
			p0m := mbldrV3(px-sx*0.045, 0.06, sz*pedSpanZ*0.36)
			p1m := mbldrV3(px*1.12-sx*0.045, pedH-0.02, sz*pedSpanZ*0.21)
			mbldrAddStrut(m.metal, p0m, p1m, 0.024, 0.030)
		}
	}
	// Brushed-steel structural spine connecting both pedestals.
	mbldrAddBox(m.metal, 0, pedH*0.52, 0, pedX*2.0, 0.075, 0.095)

	// Playing bed, electric tournament-blue felt, matte-black rails, chrome corner caps.
	mbldrBuildPlayfieldAndRails(sp, m, true, false)
	mbldrBuildSixPockets(sp, m, "modern")

	// Props: tournament 15-ball rack + cue ball, matte-black composite rack, chalk, twin modern cues.
	if opts.Balls {
		mbldrBuildPoolBalls(sp, rng, m, opts.Rack, m.wood)
	} else if opts.Rack {
		mbldrBuildTriangleRack(sp, m.wood, sp.playHalfX*0.42, 0, 0.0285)
	}
	if opts.Cues {
		mbldrBuildChalkCube(m.ballBlue, m.ballWhite, hw-sp.railW*0.45, sp.h, -hd+sp.railW*0.45, 0.024)
		mbldrBuildRestingCues(sp, rng, m, false)
	}
}

// ---------------------------------------------------------------------------
// Playing Surface, Cushioned Rails, Diamond Sights & Six Pockets
// ---------------------------------------------------------------------------

const (
	mbldrFeltInset  = 1.6   // how much smaller than the table the felt is, in rail widths
	mbldrFeltRecess = 0.010 // how far below the felt's surface the wood under it ends, in metres
)

// mbldrAddUnderFelt adds a box of the cabinet, w by h by d and level with the playing surface, with a recess for the felt: its top would lie in the plane of the felt and show through it.
func mbldrAddUnderFelt(wood *mbldrSubmesh, sp mbldrTableSpec, w, h, d float64) {
	mbldrAddBox(wood, 0, sp.feltY-(h+mbldrFeltRecess)*0.5, 0, w, h-mbldrFeltRecess, d)
	feltW, feltD := sp.w-sp.railW*mbldrFeltInset, sp.d-sp.railW*mbldrFeltInset
	y := sp.feltY - mbldrFeltRecess*0.5
	for _, s := range []float64{-1, 1} {
		mbldrAddBox(wood, 0, y, s*(d+feltD)*0.25, w, mbldrFeltRecess, (d-feltD)*0.5)
		mbldrAddBox(wood, s*(w+feltW)*0.25, y, 0, (w-feltW)*0.5, mbldrFeltRecess, feltD)
	}
}

func mbldrBuildPlayfieldAndRails(sp mbldrTableSpec, m *mbldrMats, withSights bool, withBaulkLine bool) {
	hw, hd := sp.w*0.5, sp.d*0.5
	bedThick := 0.032

	// Slate/felt playing surface bed.
	mbldrAddBox(m.felt, 0, sp.feltY-bedThick*0.5, 0, sp.w-sp.railW*mbldrFeltInset, bedThick, sp.d-sp.railW*mbldrFeltInset)

	// Subtle baulk line and "D" arc for snooker tables.
	if withBaulkLine {
		baulkX := -sp.playHalfX * 0.56
		mbldrAddBox(m.ballWhite, baulkX, sp.feltY+0.0008, 0, 0.004, 0.0012, sp.playHalfZ*1.94)
		// "D" semicircle toward the head (-X) rail.
		dRadius := sp.playHalfZ * 0.34
		segs := 14
		for i := 0; i < segs; i++ {
			a0 := math.Pi*0.5 + math.Pi*float64(i)/float64(segs)
			a1 := math.Pi*0.5 + math.Pi*float64(i+1)/float64(segs)
			p0 := mbldrV3(baulkX+math.Cos(a0)*dRadius, sp.feltY+0.0008, math.Sin(a0)*dRadius)
			p1 := mbldrV3(baulkX+math.Cos(a1)*dRadius, sp.feltY+0.0008, math.Sin(a1)*dRadius)
			mbldrAddStrut(m.ballWhite, p0, p1, 0.004, 0.0012)
		}
	}

	// Top wooden rails (6 segments leaving clean pocket openings at 4 corners and 2 side midpoints).
	railMidY := sp.feltY + sp.railH*0.5
	cushMidY := sp.feltY + sp.railH*0.42
	cushH := sp.railH * 0.72
	cornerGap := sp.pocketR * 1.45
	sideGap := sp.sidePR * 1.35

	// Long rails (2 segments per side: left of side pocket, right of side pocket).
	longSegLen := hw - cornerGap - sideGap
	if longSegLen > 0.05 {
		segCenterX := sideGap + longSegLen*0.5
		for _, sz := range []float64{-1, 1} {
			railZ := sz * (hd - sp.railW*0.5)
			cushZ := sz * (hd - sp.railW - sp.cushW*0.5)
			for _, sx := range []float64{-1, 1} {
				cx := sx * segCenterX
				// Outer wooden rail cap.
				mbldrAddBox(m.wood, cx, railMidY, railZ, longSegLen, sp.railH, sp.railW)
				// Inner felt-covered cushion nose.
				mbldrAddBox(m.felt, cx, cushMidY, cushZ, longSegLen-0.02, cushH, sp.cushW)
			}
		}
	}

	// Short end rails (head -X and foot +X).
	shortSegLen := sp.d - 2.0*cornerGap
	if shortSegLen > 0.05 {
		for _, sx := range []float64{-1, 1} {
			railX := sx * (hw - sp.railW*0.5)
			cushX := sx * (hw - sp.railW - sp.cushW*0.5)
			mbldrAddBox(m.wood, railX, railMidY, 0, sp.railW, sp.railH, shortSegLen)
			mbldrAddBox(m.felt, cushX, cushMidY, 0, sp.cushW, cushH, shortSegLen-0.02)
		}
	}

	// Inlaid diamond sights on top of wooden rails (3 per long rail half = 12, plus 3 per short rail = 6).
	if withSights {
		sightY := sp.h + 0.0012
		sightS := math.Min(0.014, sp.railW*0.16)
		for _, sz := range []float64{-1, 1} {
			rz := sz * (hd - sp.railW*0.5)
			for _, sx := range []float64{-1, 1} {
				for _, f := range []float64{0.25, 0.50, 0.75} {
					rx := sx * (sideGap + longSegLen*f)
					mbldrAddDiamondSight(m.ballWhite, rx, sightY, rz, sightS)
				}
			}
		}
		for _, sx := range []float64{-1, 1} {
			rx := sx * (hw - sp.railW*0.5)
			for _, f := range []float64{-0.25, 0.0, 0.25} {
				rz := f * shortSegLen
				mbldrAddDiamondSight(m.ballWhite, rx, sightY, rz, sightS)
			}
		}
	}
}

func mbldrBuildSixPockets(sp mbldrTableSpec, m *mbldrMats, style string) {
	hw, hd := sp.w*0.5, sp.d*0.5
	pr := sp.pocketR
	sr := sp.sidePR
	capY := sp.h + 0.003

	// 4 Corner pockets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (hw - sp.railW*0.72)
			pz := sz * (hd - sp.railW*0.72)
			// Dark recessed pocket hole liner.
			mbldrAddCylinder(m.leather, px, sp.feltY-0.06, pz, pr*0.92, pr*0.98, 0.064, mbldrCylSegs)
			// Corner casting / metal cap.
			capX := sx * (hw - sp.railW*0.42)
			capZ := sz * (hd - sp.railW*0.42)
			capW := sp.railW * 1.12
			mbldrAddBox(m.metal, capX, sp.feltY+sp.railH*0.52, capZ, capW, sp.railH+0.006, capW)

			// Outer leather pocket hood & drop basket for snooker/pub.
			if style == "snooker" {
				// Victorian hanging leather/cord drop net below corner pocket.
				netX := sx * (hw - sp.railW*0.48)
				netZ := sz * (hd - sp.railW*0.48)
				mbldrAddCylinder(m.leather, netX, sp.feltY-0.22, netZ, pr*0.45, pr*0.96, 0.18, mbldrCylSegs)
				// Brass C-bracket rim.
				mbldrAddCylinder(m.metal, px, capY-0.01, pz, pr*1.08, pr*1.08, 0.016, mbldrCylSegs)
			} else if style == "pub" {
				// Decorative brass corner rivets.
				mbldrAddUVSphere(m.metal, sx*(hw-sp.railW*0.18), capY, sz*(hd-sp.railW*0.18), 0.007, 8, 6)
			}
		}
	}

	// 2 Side pockets (midpoints along +/-Z).
	for _, sz := range []float64{-1, 1} {
		pz := sz * (hd - sp.railW*0.66)
		mbldrAddCylinder(m.leather, 0, sp.feltY-0.06, pz, sr*0.90, sr*0.96, 0.064, mbldrCylSegs)
		// Side pocket casting plate.
		mbldrAddBox(m.metal, 0, sp.feltY+sp.railH*0.52, sz*(hd-sp.railW*0.26), sr*2.7, sp.railH+0.006, sp.railW*0.60)
		if style == "snooker" {
			mbldrAddCylinder(m.leather, 0, sp.feltY-0.22, sz*(hd-sp.railW*0.36), sr*0.44, sr*0.92, 0.18, mbldrCylSegs)
		}
	}
}

// ---------------------------------------------------------------------------
// Balls, Triangle Rack, Chalk, Resting Cues & Brass Spider Rest
// ---------------------------------------------------------------------------

func mbldrBuildPoolBalls(sp mbldrTableSpec, rng *mbldrRNG, m *mbldrMats, withRack bool, rackMat *mbldrSubmesh) {
	r := math.Min(0.0285, sp.playHalfZ*0.055) // regulation 57mm diameter
	apexX := sp.playHalfX * 0.44
	rowStep := r * math.Sqrt(3.0) * 1.02
	colStep := r * 2.02

	// 15 balls in 5 rows; center of row 3 (index 4) is the black 8-ball.
	palette := []*mbldrSubmesh{
		m.ballYellow,          // row 0 (1)
		m.ballBlue, m.ballRed, // row 1 (2)
		m.ballAccent, m.ballBlack, m.ballGreen, // row 2 (3, center=8-ball)
		m.ballRed, m.ballYellow, m.ballBlue, m.ballAccent, // row 3 (4)
		m.ballGreen, m.ballAccent, m.ballRed, m.ballYellow, m.ballBlue, // row 4 (5)
	}

	idx := 0
	for row := 0; row < 5; row++ {
		bx := apexX + float64(row)*rowStep
		zStart := -float64(row) * colStep * 0.5
		for col := 0; col <= row; col++ {
			bz := zStart + float64(col)*colStep
			jx := rng.rangeF(-0.0008, 0.0008)
			jz := rng.rangeF(-0.0008, 0.0008)
			mbldrAddUVSphere(palette[idx], bx+jx, sp.feltY+r, bz+jz, r, mbldrSphereSegs, mbldrSphereRings)
			idx++
		}
	}

	// White cue ball in the kitchen (-X side).
	cueX := -sp.playHalfX*0.52 + rng.rangeF(-0.04, 0.04)
	cueZ := rng.rangeF(-sp.playHalfZ*0.24, sp.playHalfZ*0.24)
	mbldrAddUVSphere(m.ballWhite, cueX, sp.feltY+r, cueZ, r, mbldrSphereSegs, mbldrSphereRings)

	if withRack {
		mbldrBuildTriangleRack(sp, rackMat, apexX, 0, r)
	}
}

func mbldrBuildSnookerBalls(sp mbldrTableSpec, rng *mbldrRNG, m *mbldrMats, withRack bool) {
	r := math.Min(0.0262, sp.playHalfZ*0.036) // regulation 52.5mm snooker ball
	apexX := sp.playHalfX * 0.48
	rowStep := r * math.Sqrt(3.0) * 1.02
	colStep := r * 2.02

	// 15 red balls in tight triangle.
	for row := 0; row < 5; row++ {
		bx := apexX + float64(row)*rowStep
		zStart := -float64(row) * colStep * 0.5
		for col := 0; col <= row; col++ {
			bz := zStart + float64(col)*colStep
			mbldrAddUVSphere(m.ballRed, bx, sp.feltY+r, bz, r, mbldrSphereSegs, mbldrSphereRings)
		}
	}

	// 6 colored balls on championship spots.
	baulkX := -sp.playHalfX * 0.56
	dRad := sp.playHalfZ * 0.34
	mbldrAddUVSphere(m.ballYellow, baulkX, sp.feltY+r, dRad, r, mbldrSphereSegs, mbldrSphereRings)        // yellow
	mbldrAddUVSphere(m.ballGreen, baulkX, sp.feltY+r, -dRad, r, mbldrSphereSegs, mbldrSphereRings)        // green
	mbldrAddUVSphere(m.wood, baulkX, sp.feltY+r, 0, r, mbldrSphereSegs, mbldrSphereRings)                 // brown
	mbldrAddUVSphere(m.ballBlue, 0, sp.feltY+r, 0, r, mbldrSphereSegs, mbldrSphereRings)                  // blue (center)
	mbldrAddUVSphere(m.ballAccent, apexX-r*2.4, sp.feltY+r, 0, r, mbldrSphereSegs, mbldrSphereRings)      // pink (pyramid)
	mbldrAddUVSphere(m.ballBlack, sp.playHalfX*0.84, sp.feltY+r, 0, r, mbldrSphereSegs, mbldrSphereRings) // black

	// White cue ball inside the D.
	cueX := baulkX - dRad*0.45 + rng.rangeF(-0.02, 0.02)
	cueZ := rng.rangeF(-dRad*0.38, dRad*0.38)
	mbldrAddUVSphere(m.ballWhite, cueX, sp.feltY+r, cueZ, r, mbldrSphereSegs, mbldrSphereRings)

	if withRack {
		mbldrBuildTriangleRack(sp, m.cueWood, apexX, 0, r)
	}
}

func mbldrBuildTriangleRack(sp mbldrTableSpec, mat *mbldrSubmesh, apexX, centerZ, ballR float64) {
	rowStep := ballR * math.Sqrt(3.0) * 1.02
	wallH := ballR * 1.15
	wallT := math.Max(0.008, ballR*0.34)
	pad := ballR * 1.35

	// Three vertices of the enclosing equilateral triangle.
	vApex := mbldrV3(apexX-pad*1.25, sp.feltY+wallH*0.5, centerZ)
	baseX := apexX + 4.0*rowStep + pad*0.88
	halfBase := 2.0*ballR*2.02 + pad*1.12
	vLeft := mbldrV3(baseX, sp.feltY+wallH*0.5, centerZ-halfBase)
	vRight := mbldrV3(baseX, sp.feltY+wallH*0.5, centerZ+halfBase)

	mbldrAddStrut(mat, vApex, vLeft, wallT, wallH)
	mbldrAddStrut(mat, vLeft, vRight, wallT, wallH)
	mbldrAddStrut(mat, vRight, vApex, wallT, wallH)
}

func mbldrBuildChalkCube(chalkMat, paperMat *mbldrSubmesh, x, y, z, size float64) {
	mbldrAddBox(paperMat, x, y+size*0.46, z, size, size*0.92, size)
	mbldrAddBox(chalkMat, x, y+size*0.94, z, size*0.84, size*0.14, size*0.84)
}

func mbldrBuildRestingCues(sp mbldrTableSpec, rng *mbldrRNG, m *mbldrMats, isSnooker bool) {
	cueLen := math.Min(1.45, sp.w*0.64)
	if isSnooker {
		cueLen = math.Min(1.48, sp.w*0.44)
	}
	hw, hd := sp.w*0.5, sp.d*0.5
	yRest := sp.h + 0.013

	// Cue 1: resting diagonally across the front-left corner rail.
	jitter1 := rng.rangeF(-0.04, 0.04)
	pButt1 := mbldrV3(-hw*0.82+jitter1, yRest, hd-sp.railW*0.52)
	pTip1 := mbldrV3(-hw*0.82+cueLen*0.94+jitter1, yRest, hd*0.36)
	mbldrAddCueStick(m, pButt1, pTip1, 0.0145, 0.006)

	// Cue 2: resting along the back rail on the opposite side.
	jitter2 := rng.rangeF(-0.04, 0.04)
	pButt2 := mbldrV3(hw*0.84+jitter2, yRest, -hd+sp.railW*0.48)
	pTip2 := mbldrV3(hw*0.84-cueLen*0.96+jitter2, yRest, -hd+sp.railW*0.62)
	mbldrAddCueStick(m, pButt2, pTip2, 0.0145, 0.006)
}

func mbldrAddCueStick(m *mbldrMats, butt, tip math3d.Vec3, rButt, rTip float64) {
	// Rubber bumper at butt end (0.00..0.02).
	pBumperEnd := mbldrLerpV3(butt, tip, 0.02)
	mbldrAddTaperedRod(m.ballBlack, butt, pBumperEnd, rButt*0.92, rButt, 10)
	// Dark stained butt / grip section (0.02..0.38).
	pGripEnd := mbldrLerpV3(butt, tip, 0.38)
	mbldrAddTaperedRod(m.wood, pBumperEnd, pGripEnd, rButt, rButt*0.78, 10)
	// Brass joint collar (0.38..0.40).
	pJointEnd := mbldrLerpV3(butt, tip, 0.40)
	mbldrAddTaperedRod(m.metal, pGripEnd, pJointEnd, rButt*0.79, rButt*0.77, 10)
	// Maple/ash tapered shaft (0.40..0.97).
	pShaftEnd := mbldrLerpV3(butt, tip, 0.97)
	mbldrAddTaperedRod(m.cueWood, pJointEnd, pShaftEnd, rButt*0.76, rTip*1.04, 10)
	// Ivory ferrule (0.97..0.99).
	pFerruleEnd := mbldrLerpV3(butt, tip, 0.99)
	mbldrAddTaperedRod(m.ballWhite, pShaftEnd, pFerruleEnd, rTip*1.04, rTip, 10)
	// Blue leather tip (0.99..1.00).
	mbldrAddTaperedRod(m.ballBlue, pFerruleEnd, tip, rTip, rTip*0.88, 10)
}

func mbldrBuildBrassSpiderRest(sp mbldrTableSpec, m *mbldrMats) {
	hd := sp.d * 0.5
	restLen := math.Min(1.55, sp.w*0.44)
	yRest := sp.h + 0.014
	zRest := hd - sp.railW*0.46
	xStart := sp.w * 0.06
	xEnd := xStart + restLen

	// Long wooden rest shaft.
	mbldrAddTaperedRod(m.cueWood, mbldrV3(xStart, yRest, zRest), mbldrV3(xEnd-0.06, yRest, zRest), 0.011, 0.0095, 10)
	// Brass ferrule socket.
	mbldrAddTaperedRod(m.metal, mbldrV3(xEnd-0.06, yRest, zRest), mbldrV3(xEnd, yRest, zRest), 0.012, 0.012, 10)
	// Iconic crossed X-shaped brass rest head.
	mbldrAddStrut(m.metal, mbldrV3(xEnd, yRest-0.022, zRest-0.042), mbldrV3(xEnd, yRest+0.032, zRest+0.042), 0.008, 0.010)
	mbldrAddStrut(m.metal, mbldrV3(xEnd, yRest-0.022, zRest+0.042), mbldrV3(xEnd, yRest+0.032, zRest-0.042), 0.008, 0.010)
	mbldrAddBox(m.metal, xEnd, yRest+0.005, zRest, 0.014, 0.018, 0.026)
}

// ---------------------------------------------------------------------------
// Primitive Mesh Builders (clean normals, UVs, finite positions)
// ---------------------------------------------------------------------------

func (s *mbldrSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	base := uint32(len(s.positions))
	nn := mbldrNormalize3(n)
	s.positions = append(s.positions, p0, p1, p2, p3)
	s.normals = append(s.normals, nn, nn, nn, nn)
	s.uvs = append(s.uvs, uv0, uv1, uv2, uv3)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func mbldrAddBox(s *mbldrSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	u0 := math3d.Vec2{X: 0, Y: 0}
	u1 := math3d.Vec2{X: 1, Y: 0}
	u2 := math3d.Vec2{X: 1, Y: 1}
	u3 := math3d.Vec2{X: 0, Y: 1}

	// +Y top
	s.addQuad(mbldrV3(x0, y1, z1), mbldrV3(x1, y1, z1), mbldrV3(x1, y1, z0), mbldrV3(x0, y1, z0), mbldrV3(0, 1, 0), u0, u1, u2, u3)
	// -Y bottom
	s.addQuad(mbldrV3(x0, y0, z0), mbldrV3(x1, y0, z0), mbldrV3(x1, y0, z1), mbldrV3(x0, y0, z1), mbldrV3(0, -1, 0), u0, u1, u2, u3)
	// +Z front
	s.addQuad(mbldrV3(x0, y0, z1), mbldrV3(x1, y0, z1), mbldrV3(x1, y1, z1), mbldrV3(x0, y1, z1), mbldrV3(0, 0, 1), u0, u1, u2, u3)
	// -Z back
	s.addQuad(mbldrV3(x1, y0, z0), mbldrV3(x0, y0, z0), mbldrV3(x0, y1, z0), mbldrV3(x1, y1, z0), mbldrV3(0, 0, -1), u0, u1, u2, u3)
	// +X right
	s.addQuad(mbldrV3(x1, y0, z1), mbldrV3(x1, y0, z0), mbldrV3(x1, y1, z0), mbldrV3(x1, y1, z1), mbldrV3(1, 0, 0), u0, u1, u2, u3)
	// -X left
	s.addQuad(mbldrV3(x0, y0, z0), mbldrV3(x0, y0, z1), mbldrV3(x0, y1, z1), mbldrV3(x0, y1, z0), mbldrV3(-1, 0, 0), u0, u1, u2, u3)
}

func mbldrAddDiamondSight(s *mbldrSubmesh, cx, cy, cz, r float64) {
	base := uint32(len(s.positions))
	n := mbldrV3(0, 1, 0)
	s.positions = append(s.positions,
		mbldrV3(cx, cy, cz-r),
		mbldrV3(cx+r*0.7, cy, cz),
		mbldrV3(cx, cy, cz+r),
		mbldrV3(cx-r*0.7, cy, cz),
	)
	s.normals = append(s.normals, n, n, n, n)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: 0.5, Y: 0},
		math3d.Vec2{X: 1, Y: 0.5},
		math3d.Vec2{X: 0.5, Y: 1},
		math3d.Vec2{X: 0, Y: 0.5},
	)
	s.indices = append(s.indices, base, base+2, base+1, base, base+3, base+2)
}

func mbldrAddStrut(s *mbldrSubmesh, p0, p1 math3d.Vec3, width, height float64) {
	axis := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	length := mbldrLen3(axis)
	if length < 1e-6 {
		return
	}
	fwd := mbldrNormalize3(axis)
	upRef := mbldrV3(0, 1, 0)
	if math.Abs(float64(fwd.Y)) > 0.96 {
		upRef = mbldrV3(1, 0, 0)
	}
	right := mbldrNormalize3(mbldrCross3(fwd, upRef))
	up := mbldrNormalize3(mbldrCross3(right, fwd))

	hw := float32(width * 0.5)
	hh := float32(height * 0.5)

	corner := func(p math3d.Vec3, sr, su float32) math3d.Vec3 {
		return math3d.Vec3{
			X: p.X + right.X*(sr*hw) + up.X*(su*hh),
			Y: p.Y + right.Y*(sr*hw) + up.Y*(su*hh),
			Z: p.Z + right.Z*(sr*hw) + up.Z*(su*hh),
		}
	}

	a00 := corner(p0, -1, -1)
	a10 := corner(p0, 1, -1)
	a11 := corner(p0, 1, 1)
	a01 := corner(p0, -1, 1)

	b00 := corner(p1, -1, -1)
	b10 := corner(p1, 1, -1)
	b11 := corner(p1, 1, 1)
	b01 := corner(p1, -1, 1)

	u0 := math3d.Vec2{X: 0, Y: 0}
	u1 := math3d.Vec2{X: 1, Y: 0}
	u2 := math3d.Vec2{X: 1, Y: 1}
	u3 := math3d.Vec2{X: 0, Y: 1}

	negUp := math3d.Vec3{X: -up.X, Y: -up.Y, Z: -up.Z}
	negRight := math3d.Vec3{X: -right.X, Y: -right.Y, Z: -right.Z}
	negFwd := math3d.Vec3{X: -fwd.X, Y: -fwd.Y, Z: -fwd.Z}

	s.addQuad(a01, a11, b11, b01, up, u0, u3, u2, u1)
	s.addQuad(a10, a00, b00, b10, negUp, u0, u3, u2, u1)
	s.addQuad(a10, b10, b11, a11, right, u0, u3, u2, u1)
	s.addQuad(b00, a00, a01, b01, negRight, u0, u3, u2, u1)
	s.addQuad(a00, a10, a11, a01, negFwd, u0, u3, u2, u1)
	s.addQuad(b10, b00, b01, b11, fwd, u0, u3, u2, u1)
}

func mbldrAddTaperedRod(s *mbldrSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	axis := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	length := mbldrLen3(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	fwd := mbldrNormalize3(axis)
	upRef := mbldrV3(0, 1, 0)
	if math.Abs(float64(fwd.Y)) > 0.96 {
		upRef = mbldrV3(1, 0, 0)
	}
	uAxis := mbldrNormalize3(mbldrCross3(fwd, upRef))
	vAxis := mbldrNormalize3(mbldrCross3(uAxis, fwd))

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * t
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radDir := math3d.Vec3{
			X: uAxis.X*ca + vAxis.X*sa,
			Y: uAxis.Y*ca + vAxis.Y*sa,
			Z: uAxis.Z*ca + vAxis.Z*sa,
		}
		q0 := math3d.Vec3{
			X: p0.X + radDir.X*float32(r0),
			Y: p0.Y + radDir.Y*float32(r0),
			Z: p0.Z + radDir.Z*float32(r0),
		}
		q1 := math3d.Vec3{
			X: p1.X + radDir.X*float32(r1),
			Y: p1.Y + radDir.Y*float32(r1),
			Z: p1.Z + radDir.Z*float32(r1),
		}
		n := mbldrNormalize3(radDir)
		s.positions = append(s.positions, q0, q1)
		s.normals = append(s.normals, n, n)
		s.uvs = append(s.uvs, math3d.Vec2{X: float32(t), Y: 0}, math3d.Vec2{X: float32(t), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		s.indices = append(s.indices, i0, i0+3, i0+2, i0, i0+1, i0+3)
	}

	// End caps.
	negFwd := math3d.Vec3{X: -fwd.X, Y: -fwd.Y, Z: -fwd.Z}
	c0 := uint32(len(s.positions))
	s.positions = append(s.positions, p0)
	s.normals = append(s.normals, negFwd)
	s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		q := math3d.Vec3{
			X: p0.X + (uAxis.X*ca+vAxis.X*sa)*float32(r0),
			Y: p0.Y + (uAxis.Y*ca+vAxis.Y*sa)*float32(r0),
			Z: p0.Z + (uAxis.Z*ca+vAxis.Z*sa)*float32(r0),
		}
		s.positions = append(s.positions, q)
		s.normals = append(s.normals, negFwd)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices, c0, c0+1+uint32(i), c0+1+uint32(i+1))
	}

	c1 := uint32(len(s.positions))
	s.positions = append(s.positions, p1)
	s.normals = append(s.normals, fwd)
	s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		q := math3d.Vec3{
			X: p1.X + (uAxis.X*ca+vAxis.X*sa)*float32(r1),
			Y: p1.Y + (uAxis.Y*ca+vAxis.Y*sa)*float32(r1),
			Z: p1.Z + (uAxis.Z*ca+vAxis.Z*sa)*float32(r1),
		}
		s.positions = append(s.positions, q)
		s.normals = append(s.normals, fwd)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices, c1, c1+1+uint32(i+1), c1+1+uint32(i))
	}
}

func mbldrAddCylinder(s *mbldrSubmesh, cx, y0, cz, rBot, rTop, h float64, segs int) {
	if h <= 1e-6 || segs < 3 {
		return
	}
	y1 := y0 + h
	base := uint32(len(s.positions))
	slope := (rBot - rTop) / h
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mbldrNormalize3(mbldrV3(ca, slope, sa))
		s.positions = append(s.positions,
			mbldrV3(cx+rBot*ca, y0, cz+rBot*sa),
			mbldrV3(cx+rTop*ca, y1, cz+rTop*sa),
		)
		s.normals = append(s.normals, n, n)
		s.uvs = append(s.uvs, math3d.Vec2{X: float32(t), Y: 0}, math3d.Vec2{X: float32(t), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		s.indices = append(s.indices, i0, i0+1, i0+3, i0, i0+3, i0+2)
	}

	// Bottom cap.
	bCenter := uint32(len(s.positions))
	s.positions = append(s.positions, mbldrV3(cx, y0, cz))
	s.normals = append(s.normals, mbldrV3(0, -1, 0))
	s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		s.positions = append(s.positions, mbldrV3(cx+rBot*ca, y0, cz+rBot*sa))
		s.normals = append(s.normals, mbldrV3(0, -1, 0))
		s.uvs = append(s.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices, bCenter, bCenter+1+uint32(i), bCenter+1+uint32(i+1))
	}

	// Top cap.
	tCenter := uint32(len(s.positions))
	s.positions = append(s.positions, mbldrV3(cx, y1, cz))
	s.normals = append(s.normals, mbldrV3(0, 1, 0))
	s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		s.positions = append(s.positions, mbldrV3(cx+rTop*ca, y1, cz+rTop*sa))
		s.normals = append(s.normals, mbldrV3(0, 1, 0))
		s.uvs = append(s.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices, tCenter, tCenter+1+uint32(i+1), tCenter+1+uint32(i))
	}
}

func mbldrAddLathe(s *mbldrSubmesh, cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for r := 0; r < len(profile)-1; r++ {
		r0, y0 := profile[r][0], profile[r][1]
		r1, y1 := profile[r+1][0], profile[r+1][1]
		dy := y1 - y0
		dr := r0 - r1
		v0 := float32(r) / float32(len(profile)-1)
		v1 := float32(r+1) / float32(len(profile)-1)
		base := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := 2.0 * math.Pi * t
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mbldrNormalize3(mbldrV3(ca*dy, dr, sa*dy))
			s.positions = append(s.positions,
				mbldrV3(cx+r0*ca, y0, cz+r0*sa),
				mbldrV3(cx+r1*ca, y1, cz+r1*sa),
			)
			s.normals = append(s.normals, n, n)
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(t), Y: v0}, math3d.Vec2{X: float32(t), Y: v1})
		}
		for i := 0; i < segs; i++ {
			i0 := base + uint32(i*2)
			s.indices = append(s.indices, i0, i0+1, i0+3, i0, i0+3, i0+2)
		}
	}
}

func mbldrAddUVSphere(s *mbldrSubmesh, cx, cy, cz, r float64, segs, rings int) {
	if r <= 1e-6 || segs < 4 || rings < 3 {
		return
	}
	base := uint32(len(s.positions))
	stride := uint32(segs + 1)
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := math.Pi * v
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := 2.0 * math.Pi * u
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			s.positions = append(s.positions, mbldrV3(cx+r*nx, cy+r*ny, cz+r*nz))
			s.normals = append(s.normals, mbldrNormalize3(mbldrV3(nx, ny, nz)))
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + stride
			s.indices = append(s.indices, a, a+1, b, a+1, b+1, b)
		}
	}
}

// ---------------------------------------------------------------------------
// Math, Grounding, PRNG & Atomic IO Helpers
// ---------------------------------------------------------------------------

func mbldrGround(subs []*mbldrSubmesh) {
	minY := math.Inf(1)
	for _, sub := range subs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	offY := float32(minY)
	for _, sub := range subs {
		for i := range sub.positions {
			sub.positions[i].Y -= offY
		}
	}
}

type mbldrRNG struct {
	state uint64
}

func mbldrNewRNG(seed int64) *mbldrRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mbldrRNG{state: s}
}

func (r *mbldrRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mbldrRNG) nextF() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mbldrRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF()
}

func mbldrV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mbldrLerpV3(a, b math3d.Vec3, t float64) math3d.Vec3 {
	tf := float32(t)
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*tf,
		Y: a.Y + (b.Y-a.Y)*tf,
		Z: a.Z + (b.Z-a.Z)*tf,
	}
}

func mbldrCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mbldrLen3(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mbldrNormalize3(v math3d.Vec3) math3d.Vec3 {
	l := mbldrLen3(v)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mbldrSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mbldrSRGBVec4(r, g, b float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mbldrSRGBToLinear(r),
		Y: mbldrSRGBToLinear(g),
		Z: mbldrSRGBToLinear(b),
		W: 1.0,
	}
}

func mbldrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mbldrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpooltable-*.tmp")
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
