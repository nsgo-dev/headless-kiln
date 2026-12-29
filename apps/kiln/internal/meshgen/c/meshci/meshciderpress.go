package meshci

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

const (
	mcdpDefaultStyle = "twintub"
	mcdpDefaultSeed  = int64(1)
	mcdpMinDim       = 0.1
	mcdpMaxDim       = 20.0
)

var MeshciderpressCommand = &clikit.Command{
	Name:    "meshciderpress",
	Summary: "Generate procedural orchard apple cider press GLBs (twintub, rack, tabletop)",
	Define:  mcdpDefine,
}

type mcdpOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Apples bool
	Seed   int64
}

type mcdpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Apples    bool       `json:"apples"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcdpResult struct {
	clikit.Result
	mcdpReport
}

func mcdpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		apples  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcdpDefaultStyle, "cider press `style`: twintub, rack, or tabletop")
	fs.Float64Var(&width, "width", 0, "overall width in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall depth in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall height in `metres` (0 uses style default)")
	fs.BoolVar(&apples, "apples", true, "include orchard apple basket, hopper apples, and cider vessel props")
	fs.Int64Var(&seed, "seed", mcdpDefaultSeed, "deterministic PRNG `seed` for organic prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ciderpress takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ciderpress needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mcdpValidStyle(style) {
			return clikit.Usagef("-style must be twintub, rack, or tabletop, got %q", style)
		}

		if err := mcdpValidateDim("-width", width); err != nil {
			return clikit.Usagef("%v", err)
		}
		if err := mcdpValidateDim("-depth", depth); err != nil {
			return clikit.Usagef("%v", err)
		}
		if err := mcdpValidateDim("-height", height); err != nil {
			return clikit.Usagef("%v", err)
		}

		opts := mcdpOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Apples: apples,
			Seed:   seed,
		}

		rep, err := mcdpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcdpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshciderpress"},
			mcdpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, apples=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Apples,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcdpValidStyle(style string) bool {
	switch style {
	case "twintub", "rack", "tabletop":
		return true
	default:
		return false
	}
}

func mcdpValidateDim(name string, v float64) error {
	if !mcdpIsFinite(v) || v < 0 {
		return fmt.Errorf("%s must be finite and >= 0, got %v", name, v)
	}
	if v > 0 && (v < mcdpMinDim || v > mcdpMaxDim) {
		return fmt.Errorf("%s must be 0 or in [%v, %v], got %v", name, mcdpMinDim, mcdpMaxDim, v)
	}
	return nil
}

type mcdpSceneBuffers struct {
	oak        *mcdpSubmesh
	redwood    *mcdpSubmesh
	iron       *mcdpSubmesh
	burlap     *mcdpSubmesh
	ceramic    *mcdpSubmesh
	wicker     *mcdpSubmesh
	appleRed   *mcdpSubmesh
	appleGreen *mcdpSubmesh
}

func mcdpNewBuffers() *mcdpSceneBuffers {
	return &mcdpSceneBuffers{
		oak:        &mcdpSubmesh{},
		redwood:    &mcdpSubmesh{},
		iron:       &mcdpSubmesh{},
		burlap:     &mcdpSubmesh{},
		ceramic:    &mcdpSubmesh{},
		wicker:     &mcdpSubmesh{},
		appleRed:   &mcdpSubmesh{},
		appleGreen: &mcdpSubmesh{},
	}
}

func (b *mcdpSceneBuffers) all() []*mcdpSubmesh {
	return []*mcdpSubmesh{
		b.oak,
		b.redwood,
		b.iron,
		b.burlap,
		b.ceramic,
		b.wicker,
		b.appleRed,
		b.appleGreen,
	}
}

func mcdpBuildModel(opts mcdpOptions) (*scenemodel.Built, mcdpReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcdpDefaultStyle
	}
	if !mcdpValidStyle(style) {
		return nil, mcdpReport{}, fmt.Errorf("gen mesh ciderpress: unsupported style %q", opts.Style)
	}
	if err := mcdpValidateDim("width", opts.Width); err != nil {
		return nil, mcdpReport{}, fmt.Errorf("gen mesh ciderpress: %w", err)
	}
	if err := mcdpValidateDim("depth", opts.Depth); err != nil {
		return nil, mcdpReport{}, fmt.Errorf("gen mesh ciderpress: %w", err)
	}
	if err := mcdpValidateDim("height", opts.Height); err != nil {
		return nil, mcdpReport{}, fmt.Errorf("gen mesh ciderpress: %w", err)
	}

	bufs := mcdpNewBuffers()
	rng := mcdpNewRNG(opts.Seed)

	switch style {
	case "twintub":
		mcdpBuildTwinTub(bufs, rng, opts.Apples)
	case "rack":
		mcdpBuildRack(bufs, rng, opts.Apples)
	case "tabletop":
		mcdpBuildTabletop(bufs, rng, opts.Apples)
	}

	mcdpGroundAndFit(bufs.all(), opts.Width, opts.Depth, opts.Height)

	type mcdpSlot struct {
		sub *mcdpSubmesh
		mat scenemodel.Material
	}
	oakCol := mcdpSRGB(0x8d, 0x60, 0x36)
	redwoodCol := mcdpSRGB(0x8f, 0x29, 0x20)
	ironCol := mcdpSRGB(0x28, 0x2a, 0x2e)
	burlapCol := mcdpSRGB(0xb8, 0x9e, 0x74)
	ceramicCol := mcdpSRGB(0xc9, 0xb3, 0x93)
	wickerCol := mcdpSRGB(0xa3, 0x7b, 0x46)
	appleRedCol := mcdpSRGB(0xb8, 0x1d, 0x18)
	appleGreenCol := mcdpSRGB(0x5b, 0x94, 0x26)

	slots := []mcdpSlot{
		{
			sub: bufs.oak,
			mat: scenemodel.Material{
				Name:      "ciderpress_oak",
				BaseColor: math3d.Vec4{X: oakCol[0], Y: oakCol[1], Z: oakCol[2], W: 1},
				Roughness: 0.72,
				Metallic:  0.02,
			},
		},
		{
			sub: bufs.redwood,
			mat: scenemodel.Material{
				Name:      "ciderpress_redwood",
				BaseColor: math3d.Vec4{X: redwoodCol[0], Y: redwoodCol[1], Z: redwoodCol[2], W: 1},
				Roughness: 0.62,
				Metallic:  0.02,
			},
		},
		{
			sub: bufs.iron,
			mat: scenemodel.Material{
				Name:      "ciderpress_iron",
				BaseColor: math3d.Vec4{X: ironCol[0], Y: ironCol[1], Z: ironCol[2], W: 1},
				Roughness: 0.46,
				Metallic:  0.86,
			},
		},
		{
			sub: bufs.burlap,
			mat: scenemodel.Material{
				Name:      "ciderpress_burlap",
				BaseColor: math3d.Vec4{X: burlapCol[0], Y: burlapCol[1], Z: burlapCol[2], W: 1},
				Roughness: 0.92,
				Metallic:  0.0,
			},
		},
		{
			sub: bufs.ceramic,
			mat: scenemodel.Material{
				Name:      "ciderpress_ceramic",
				BaseColor: math3d.Vec4{X: ceramicCol[0], Y: ceramicCol[1], Z: ceramicCol[2], W: 1},
				Roughness: 0.24,
				Metallic:  0.02,
			},
		},
		{
			sub: bufs.wicker,
			mat: scenemodel.Material{
				Name:      "ciderpress_wicker",
				BaseColor: math3d.Vec4{X: wickerCol[0], Y: wickerCol[1], Z: wickerCol[2], W: 1},
				Roughness: 0.86,
				Metallic:  0.0,
			},
		},
		{
			sub: bufs.appleRed,
			mat: scenemodel.Material{
				Name:      "ciderpress_apple_red",
				BaseColor: math3d.Vec4{X: appleRedCol[0], Y: appleRedCol[1], Z: appleRedCol[2], W: 1},
				Roughness: 0.20,
				Metallic:  0.0,
			},
		},
		{
			sub: bufs.appleGreen,
			mat: scenemodel.Material{
				Name:      "ciderpress_apple_green",
				BaseColor: math3d.Vec4{X: appleGreenCol[0], Y: appleGreenCol[1], Z: appleGreenCol[2], W: 1},
				Roughness: 0.22,
				Metallic:  0.0,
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
	node := scene3d.NewNode("ciderpress")
	if err := root.AddChild(node); err != nil {
		return nil, mcdpReport{}, fmt.Errorf("gen mesh ciderpress: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ciderpress": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ciderpress",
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

	rep := mcdpReport{
		Style:     style,
		Width:     mcdpCleanZero(bMax[0] - bMin[0]),
		Depth:     mcdpCleanZero(bMax[2] - bMin[2]),
		Height:    mcdpCleanZero(bMax[1] - bMin[1]),
		Apples:    opts.Apples,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcdpCleanVec3(bMin),
		BoundsMax: mcdpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcdpWriteGLB(outPath string, opts mcdpOptions) (mcdpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcdpReport{}, errors.New("gen mesh ciderpress: output path is required")
	}

	built, rep, err := mcdpBuildModel(opts)
	if err != nil {
		return mcdpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcdpReport{}, fmt.Errorf("gen mesh ciderpress: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcdpReport{}, fmt.Errorf("gen mesh ciderpress: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mcdpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcdpReport{}, fmt.Errorf("gen mesh ciderpress: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Twin-Tub New England Cider Mill
// -----------------------------------------------------------------------------

func mcdpBuildTwinTub(b *mcdpSceneBuffers, rng *mcdpRNG, withApples bool) {
	// Frame footprint: X in [-0.56, 0.56], Z in [-0.34, 0.34], bed at Y = 0.50,
	// top rails at Y = 1.16.
	postX := 0.50
	postZ := 0.28
	postW := 0.085
	frameH := 1.18
	bedY := 0.50

	// Four main hardwood corner posts (painted barn-red).
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * postX
			cz := sz * postZ
			b.redwood.addBox(mcdpV3(cx, frameH*0.5, cz), postW, frameH, postW)
			// Oak foot pads at floor contact.
			b.oak.addBox(mcdpV3(cx, 0.025, cz), postW*1.28, 0.05, postW*1.28)
		}
	}

	// Lower longitudinal and cross stretchers.
	b.redwood.addBox(mcdpV3(0, 0.16, postZ), postX*2+postW, 0.075, 0.065)
	b.redwood.addBox(mcdpV3(0, 0.16, -postZ), postX*2+postW, 0.075, 0.065)
	b.redwood.addBox(mcdpV3(-postX, 0.16, 0), 0.065, 0.075, postZ*2+postW)
	b.redwood.addBox(mcdpV3(postX, 0.16, 0), 0.065, 0.075, postZ*2+postW)

	// Diagonal knee braces from lower rails up to press bed rails.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := mcdpV3(sx*(postX-0.02), 0.18, sz*postZ)
			p1 := mcdpV3(sx*(postX-0.24), bedY-0.02, sz*postZ)
			b.redwood.addBeam(p0, p1, 0.055, 0.055)
		}
	}

	// Mid-deck press bed rails and heavy oak plank bed.
	b.redwood.addBox(mcdpV3(0, bedY-0.035, postZ), postX*2+0.12, 0.085, 0.07)
	b.redwood.addBox(mcdpV3(0, bedY-0.035, -postZ), postX*2+0.12, 0.085, 0.07)
	b.redwood.addBox(mcdpV3(-postX, bedY-0.035, 0), 0.07, 0.085, postZ*2+0.10)
	b.redwood.addBox(mcdpV3(postX, bedY-0.035, 0), 0.07, 0.085, postZ*2+0.10)
	b.oak.addBox(mcdpV3(0, bedY+0.02, 0), postX*2-0.04, 0.045, postZ*2-0.02)

	// Upper longitudinal rails and end crossbeams.
	b.redwood.addBox(mcdpV3(0, frameH-0.04, postZ), postX*2+0.14, 0.08, 0.07)
	b.redwood.addBox(mcdpV3(0, frameH-0.04, -postZ), postX*2+0.14, 0.08, 0.07)
	b.redwood.addBox(mcdpV3(-postX, frameH-0.04, 0), 0.07, 0.08, postZ*2+0.10)
	b.redwood.addBox(mcdpV3(postX, frameH-0.04, 0), 0.07, 0.08, postZ*2+0.10)

	// Forged iron corner brackets and bolt heads on the frame.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			for _, y := range []float64{bedY - 0.035, frameH - 0.04} {
				b.iron.addBox(mcdpV3(sx*postX, y, sz*(postZ+0.042)), 0.075, 0.075, 0.012)
				b.iron.addCylinder(mcdpV3(sx*postX, y, sz*(postZ+0.052)), mcdpV3(0, 0, sz), 0.012, 0.014, 8, true)
			}
		}
	}

	// Sliding wooden juice catch tray on top of the press bed with front runoff spout.
	trayY := bedY + 0.055
	trayW := 0.88
	trayD := 0.50
	b.oak.addBox(mcdpV3(0, trayY, 0), trayW, 0.024, trayD)
	// Raised tray curbs (back, left, right, and split front around spout).
	b.oak.addBox(mcdpV3(0, trayY+0.026, -trayD*0.5+0.015), trayW, 0.044, 0.03)
	b.oak.addBox(mcdpV3(-trayW*0.5+0.015, trayY+0.026, 0), 0.03, 0.044, trayD)
	b.oak.addBox(mcdpV3(trayW*0.5-0.015, trayY+0.026, 0), 0.03, 0.044, trayD)
	b.oak.addBox(mcdpV3(-0.27, trayY+0.026, trayD*0.5-0.015), 0.34, 0.044, 0.03)
	b.oak.addBox(mcdpV3(0.27, trayY+0.026, trayD*0.5-0.015), 0.34, 0.044, 0.03)

	// Angled front runoff spout (positioned toward left-center under the pressing tub).
	spoutX := -0.10
	b.oak.addBeam(mcdpV3(spoutX, trayY+0.005, trayD*0.5-0.02), mcdpV3(spoutX, trayY-0.035, trayD*0.5+0.19), 0.095, 0.022)
	b.oak.addBeam(mcdpV3(spoutX-0.042, trayY+0.026, trayD*0.5-0.02), mcdpV3(spoutX-0.042, trayY-0.014, trayD*0.5+0.19), 0.016, 0.034)
	b.oak.addBeam(mcdpV3(spoutX+0.042, trayY+0.026, trayD*0.5-0.02), mcdpV3(spoutX+0.042, trayY-0.014, trayD*0.5+0.19), 0.016, 0.034)
	b.iron.addBox(mcdpV3(spoutX, trayY-0.036, trayD*0.5+0.185), 0.098, 0.010, 0.026)

	// Twin slatted oak press tubs on the juice tray.
	tubBaseY := trayY + 0.014
	tubR := 0.175
	tubH := 0.34
	leftTubX := -0.22
	rightTubX := 0.22
	mcdpAddSlattedTub(b, mcdpV3(leftTubX, tubBaseY, 0), tubR, tubH, 18)
	mcdpAddSlattedTub(b, mcdpV3(rightTubX, tubBaseY, 0), tubR, tubH, 18)

	// Left tub: burlap press cloth edge, wooden follower lid, and hardwood pressing blocks.
	b.burlap.addCylinder(mcdpV3(leftTubX, tubBaseY+tubH*0.42, 0), mcdpV3(0, 1, 0), tubR-0.020, tubH*0.76, 18, true)
	followerY := tubBaseY + tubH - 0.035
	b.oak.addCylinder(mcdpV3(leftTubX, followerY, 0), mcdpV3(0, 1, 0), tubR-0.018, 0.035, 18, true)
	b.oak.addBox(mcdpV3(leftTubX, followerY+0.045, 0), 0.22, 0.055, 0.08)
	b.oak.addBox(mcdpV3(leftTubX, followerY+0.095, 0), 0.08, 0.050, 0.22)

	// Overhead press screw crosshead beam (directly above left tub).
	beamY := frameH + 0.01
	b.redwood.addBox(mcdpV3(leftTubX, beamY, 0), 0.14, 0.12, postZ*2+0.18)
	b.iron.addBox(mcdpV3(leftTubX, beamY+0.065, 0), 0.15, 0.016, postZ*2+0.12)
	b.iron.addBox(mcdpV3(leftTubX, beamY-0.065, 0), 0.15, 0.016, postZ*2+0.12)
	// Cast-iron threaded collar flange on top & bottom of crosshead.
	b.iron.addCylinder(mcdpV3(leftTubX, beamY+0.085, 0), mcdpV3(0, 1, 0), 0.068, 0.032, 16, true)
	b.iron.addCylinder(mcdpV3(leftTubX, beamY-0.085, 0), mcdpV3(0, 1, 0), 0.062, 0.028, 16, true)

	// Vertical acme-threaded iron press screw + pressure plate + T-bar crank handle.
	screwBot := followerY + 0.13
	screwTop := beamY + 0.34
	mcdpAddThreadedScrew(b.iron, mcdpV3(leftTubX, screwBot, 0), screwTop-screwBot, 0.024, 18)
	// Iron bearing foot on top of blocking cribs.
	b.iron.addCylinder(mcdpV3(leftTubX, followerY+0.126, 0), mcdpV3(0, 1, 0), 0.065, 0.022, 16, true)
	// Top iron hub and T-bar lever handle with bulbous counterweights.
	b.iron.addCylinder(mcdpV3(leftTubX, screwTop+0.02, 0), mcdpV3(0, 1, 0), 0.044, 0.055, 14, true)
	b.iron.addCylinder(mcdpV3(leftTubX, screwTop+0.025, 0), mcdpV3(1, 0, 0), 0.016, 0.44, 12, true)
	b.iron.addSphere(mcdpV3(leftTubX-0.225, screwTop+0.025, 0), 0.032, 10, 12)
	b.iron.addSphere(mcdpV3(leftTubX+0.225, screwTop+0.025, 0), 0.032, 10, 12)

	// Right side: Top wooden apple-crusher hopper & cast-iron spoked hand flywheel.
	hopperBaseY := frameH - 0.04
	hopperH := 0.36
	mcdpAddHopper(b, mcdpV3(rightTubX, hopperBaseY, 0), 0.24, 0.24, 0.42, 0.40, hopperH)

	// Crusher chute extending down from hopper toward right tub.
	b.oak.addBox(mcdpV3(rightTubX, hopperBaseY-0.09, 0.11), 0.24, 0.16, 0.022)
	b.oak.addBox(mcdpV3(rightTubX, hopperBaseY-0.09, -0.11), 0.24, 0.16, 0.022)
	b.oak.addBox(mcdpV3(rightTubX-0.11, hopperBaseY-0.09, 0), 0.022, 0.16, 0.22)
	b.oak.addBox(mcdpV3(rightTubX+0.11, hopperBaseY-0.09, 0), 0.022, 0.16, 0.22)

	// Cast-iron grinder axle, toothed roller drum, pillow bearings, and spoked flywheel.
	axleY := hopperBaseY + 0.06
	b.iron.addCylinder(mcdpV3(rightTubX+0.06, axleY, 0), mcdpV3(1, 0, 0), 0.018, 0.52, 12, true)
	b.iron.addCylinder(mcdpV3(rightTubX, axleY, 0), mcdpV3(1, 0, 0), 0.065, 0.21, 14, true)
	// Pillow-block bearings on hopper sides.
	b.iron.addBox(mcdpV3(rightTubX-0.13, axleY, 0), 0.035, 0.065, 0.075)
	b.iron.addBox(mcdpV3(rightTubX+0.13, axleY, 0), 0.035, 0.065, 0.075)

	// Large cast-iron spoked hand flywheel on the right side (X = rightTubX + 0.31).
	wheelCenter := mcdpV3(rightTubX+0.31, axleY, 0)
	mcdpAddFlywheel(b, wheelCenter, 0.27, 6)

	if withApples {
		// Low oak stool and stoneware cider jug beneath the front runoff spout.
		stoolPos := mcdpV3(spoutX, 0, trayD*0.5+0.18)
		b.oak.addBox(mcdpV3(stoolPos.x, 0.11, stoolPos.z), 0.24, 0.028, 0.24)
		for _, lx := range []float64{-0.085, 0.085} {
			for _, lz := range []float64{-0.085, 0.085} {
				b.oak.addBox(mcdpV3(stoolPos.x+lx, 0.055, stoolPos.z+lz), 0.032, 0.11, 0.032)
			}
		}
		mcdpAddCiderJug(b, mcdpV3(stoolPos.x, 0.124, stoolPos.z), 0.28)

		// Wicker bushel basket beside the left side of the press brimming with apples.
		basketPos := mcdpV3(-postX-0.25, 0, 0.12)
		mcdpAddWickerBasket(b, basketPos, 0.145, 0.195, 0.26)
		mcdpAddAppleMound(b, rng, mcdpV3(basketPos.x, 0.245, basketPos.z), 0.155, 16)

		// Fresh orchard apples piled inside the top crusher hopper.
		mcdpAddAppleMound(b, rng, mcdpV3(rightTubX, hopperBaseY+hopperH-0.06, 0), 0.145, 11)

		// A few apples visible in the open right tub.
		mcdpAddAppleMound(b, rng, mcdpV3(rightTubX, tubBaseY+tubH-0.07, 0), 0.12, 8)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Rustic Stacked Cloth-Cheese & Slatted-Rack Orchard Press
// -----------------------------------------------------------------------------

func mcdpBuildRack(b *mcdpSceneBuffers, rng *mcdpRNG, withApples bool) {
	// Massive timber gantry press: X in [-0.66, 0.66], Z in [-0.42, 0.42], height ~1.82m.
	colX := 0.56
	sillZ := 0.38
	bedY := 0.52
	beamY := 1.44

	// Heavy oak ground sills (left and right) with front/back cross ties.
	for _, sx := range []float64{-1, 1} {
		b.oak.addBox(mcdpV3(sx*colX, 0.06, 0), 0.16, 0.12, sillZ*2+0.12)
	}
	b.oak.addBox(mcdpV3(0, 0.06, -0.26), colX*2, 0.10, 0.12)
	b.oak.addBox(mcdpV3(0, 0.06, 0.26), colX*2, 0.10, 0.12)

	// Twin double-cheeked vertical oak gantry columns + diagonal gusset braces.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-0.11, 0.11} {
			b.oak.addBox(mcdpV3(sx*colX, 0.80, sz), 0.11, 1.44, 0.10)
		}
		// Column cap blocks.
		b.oak.addBox(mcdpV3(sx*colX, 1.54, 0), 0.15, 0.06, 0.34)
		// Front & rear diagonal braces down to the ground sills.
		b.oak.addBeam(mcdpV3(sx*colX, 0.11, sillZ-0.04), mcdpV3(sx*colX, 0.56, 0.12), 0.08, 0.08)
		b.oak.addBeam(mcdpV3(sx*colX, 0.11, -sillZ+0.04), mcdpV3(sx*colX, 0.56, -0.12), 0.08, 0.08)
	}

	// Heavy laminated overhead press beam spanning between columns.
	b.oak.addBox(mcdpV3(0, beamY, 0), colX*2+0.34, 0.20, 0.26)
	// Forged iron tie straps, plates, and bolt heads clamping the overhead beam.
	b.iron.addBox(mcdpV3(0, beamY+0.106, 0), colX*2+0.26, 0.016, 0.18)
	b.iron.addBox(mcdpV3(0, beamY-0.106, 0), colX*2+0.26, 0.016, 0.18)
	for _, sx := range []float64{-1, 1} {
		b.iron.addBox(mcdpV3(sx*colX, beamY, 0.14), 0.16, 0.22, 0.016)
		b.iron.addBox(mcdpV3(sx*colX, beamY, -0.14), 0.16, 0.22, 0.016)
		b.iron.addCylinder(mcdpV3(sx*(colX-0.04), beamY+0.05, 0.152), mcdpV3(0, 0, 1), 0.016, 0.02, 8, true)
		b.iron.addCylinder(mcdpV3(sx*(colX+0.04), beamY-0.05, 0.152), mcdpV3(0, 0, 1), 0.016, 0.02, 8, true)
	}

	// Heavy press bed support timbers and deep timber juice catch trough.
	b.oak.addBox(mcdpV3(0, bedY-0.07, -0.22), colX*2+0.16, 0.11, 0.11)
	b.oak.addBox(mcdpV3(0, bedY-0.07, 0.22), colX*2+0.16, 0.11, 0.11)
	// Catch bed floor.
	troughW := 0.86
	troughD := 0.76
	b.oak.addBox(mcdpV3(0, bedY, 0), troughW, 0.05, troughD)
	// Catch bed curbs (back, left, right, split front).
	b.oak.addBox(mcdpV3(0, bedY+0.055, -troughD*0.5+0.025), troughW, 0.075, 0.05)
	b.oak.addBox(mcdpV3(-troughW*0.5+0.025, bedY+0.055, 0), 0.05, 0.075, troughD)
	b.oak.addBox(mcdpV3(troughW*0.5-0.025, bedY+0.055, 0), 0.05, 0.075, troughD)
	b.oak.addBox(mcdpV3(-0.26, bedY+0.055, troughD*0.5-0.025), 0.34, 0.075, 0.05)
	b.oak.addBox(mcdpV3(0.26, bedY+0.055, troughD*0.5-0.025), 0.34, 0.075, 0.05)

	// Tapered wooden drainage chute protruding forward toward the cider keg.
	b.oak.addBeam(mcdpV3(0, bedY+0.01, troughD*0.5-0.02), mcdpV3(0, bedY-0.06, troughD*0.5+0.26), 0.13, 0.028)
	b.oak.addBeam(mcdpV3(-0.058, bedY+0.04, troughD*0.5-0.02), mcdpV3(-0.058, bedY-0.03, troughD*0.5+0.26), 0.02, 0.045)
	b.oak.addBeam(mcdpV3(0.058, bedY+0.04, troughD*0.5-0.02), mcdpV3(0.058, bedY-0.03, troughD*0.5+0.26), 0.02, 0.045)

	// Stacked slatted oak racks and bulging burlap press cloth "cheeses" (5 layers).
	stackY := bedY + 0.028
	rackSize := 0.62
	cheeseH := 0.088
	rackH := 0.026
	for layer := 0; layer < 5; layer++ {
		// Slatted rack (alternating slat orientation).
		mcdpAddSlattedRack(b.oak, mcdpV3(0, stackY+rackH*0.5, 0), rackSize, rackH, layer%2 == 0)
		stackY += rackH

		// Bulging folded burlap cloth cheese filled with pomace.
		jitterX := (rng.float64() - 0.5) * 0.012
		jitterZ := (rng.float64() - 0.5) * 0.012
		mcdpAddBurlapCheese(b.burlap, mcdpV3(jitterX, stackY+cheeseH*0.5, jitterZ), rackSize*0.86, cheeseH)
		stackY += cheeseH
	}
	// Top slatted rack + thick oak pressing platen + crossed cribbing blocks.
	mcdpAddSlattedRack(b.oak, mcdpV3(0, stackY+rackH*0.5, 0), rackSize, rackH, true)
	stackY += rackH
	b.oak.addBox(mcdpV3(0, stackY+0.028, 0), rackSize*0.92, 0.056, rackSize*0.92)
	stackY += 0.056
	b.oak.addBox(mcdpV3(0, stackY+0.04, 0), 0.44, 0.08, 0.14)
	stackY += 0.08

	// Central forged iron screw, thrust plate, ratchet collar, and twin capstan lever bars.
	b.iron.addCylinder(mcdpV3(0, stackY+0.018, 0), mcdpV3(0, 1, 0), 0.10, 0.036, 18, true)
	screwBot := stackY + 0.035
	screwTop := beamY + 0.38
	mcdpAddThreadedScrew(b.iron, mcdpV3(0, screwBot, 0), screwTop-screwBot, 0.034, 22)
	// Heavy cast-iron beam nut collar & ratchet head.
	b.iron.addCylinder(mcdpV3(0, beamY+0.13, 0), mcdpV3(0, 1, 0), 0.095, 0.045, 16, true)
	b.iron.addCylinder(mcdpV3(0, beamY-0.13, 0), mcdpV3(0, 1, 0), 0.088, 0.042, 16, true)
	// Capstan drum at top of screw with two perpendicular lever bars.
	capY := screwTop - 0.03
	b.iron.addCylinder(mcdpV3(0, capY, 0), mcdpV3(0, 1, 0), 0.072, 0.09, 16, true)
	b.iron.addCylinder(mcdpV3(0, capY, 0), mcdpV3(1, 0, 0), 0.018, 0.72, 12, true)
	b.iron.addCylinder(mcdpV3(0, capY, 0), mcdpV3(0, 0, 1), 0.018, 0.72, 12, true)
	for _, end := range []mcdpVec3{
		mcdpV3(-0.365, capY, 0), mcdpV3(0.365, capY, 0),
		mcdpV3(0, capY, -0.365), mcdpV3(0, capY, 0.365),
	} {
		b.iron.addSphere(end, 0.032, 10, 12)
	}

	if withApples {
		// Oak cider keg resting on a wooden cradle beneath the drainage chute.
		kegPos := mcdpV3(0, 0, troughD*0.5+0.28)
		mcdpAddCiderKeg(b, kegPos, 0.175, 0.38)

		// Wicker apple basket brimming with red/green apples beside the right gantry sill.
		basketPos := mcdpV3(colX+0.28, 0, 0.10)
		mcdpAddWickerBasket(b, basketPos, 0.15, 0.20, 0.27)
		mcdpAddAppleMound(b, rng, mcdpV3(basketPos.x, 0.255, basketPos.z), 0.16, 18)

		// Stoneware cider jug beside the left sill.
		mcdpAddCiderJug(b, mcdpV3(-colX-0.22, 0, 0.18), 0.30)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Compact Homestead Tabletop Fruit Press
// -----------------------------------------------------------------------------

func mcdpBuildTabletop(b *mcdpSceneBuffers, rng *mcdpRNG, withApples bool) {
	// Cast-iron tripod base supporting circular drip pan at Y = 0.18.
	panY := 0.18
	panR := 0.195

	// Three flared tripod legs grounded at y=0.
	for i := 0; i < 3; i++ {
		ang := float64(i)*(2*math.Pi/3.0) + math.Pi/6.0
		dx, dz := math.Cos(ang), math.Sin(ang)
		foot := mcdpV3(dx*0.21, 0.012, dz*0.21)
		top := mcdpV3(dx*0.145, panY-0.01, dz*0.145)
		b.iron.addBeam(foot, top, 0.028, 0.024)
		b.iron.addCylinder(mcdpV3(foot.x, 0.010, foot.z), mcdpV3(0, 1, 0), 0.026, 0.020, 12, true)
	}
	// Central lower stabilizer ring joining the tripod legs.
	b.iron.addTorus(mcdpV3(0, 0.085, 0), 0.165, 0.010, 24, 10)

	// Cast-iron circular drip pan with raised rim and front pouring lip.
	b.iron.addCylinder(mcdpV3(0, panY, 0), mcdpV3(0, 1, 0), panR, 0.024, 28, true)
	b.iron.addTorus(mcdpV3(0, panY+0.020, 0), panR-0.008, 0.014, 28, 10)
	// Pouring lip toward +Z.
	b.iron.addBeam(mcdpV3(0, panY+0.004, panR-0.02), mcdpV3(0, panY-0.014, panR+0.085), 0.052, 0.014)
	b.iron.addBeam(mcdpV3(-0.024, panY+0.016, panR-0.02), mcdpV3(-0.024, panY-0.002, panR+0.085), 0.008, 0.020)
	b.iron.addBeam(mcdpV3(0.024, panY+0.016, panR-0.02), mcdpV3(0.024, panY-0.002, panR+0.085), 0.008, 0.020)

	// Twin cast-iron side columns and arched top bridge.
	colX := panR + 0.018
	archY := 0.56
	for _, sx := range []float64{-1, 1} {
		b.iron.addCylinder(mcdpV3(sx*colX, panY+(archY-panY)*0.5, 0), mcdpV3(0, 1, 0), 0.016, archY-panY, 12, true)
		b.iron.addCylinder(mcdpV3(sx*colX, panY+0.018, 0), mcdpV3(0, 1, 0), 0.026, 0.032, 12, true)
	}
	// Curved cast-iron arch bridge across the top.
	const archSegs = 12
	for i := 0; i < archSegs; i++ {
		t0 := float64(i) / float64(archSegs)
		t1 := float64(i+1) / float64(archSegs)
		x0 := -colX + t0*(2*colX)
		x1 := -colX + t1*(2*colX)
		y0 := archY + 0.048*math.Sin(t0*math.Pi)
		y1 := archY + 0.048*math.Sin(t1*math.Pi)
		b.iron.addBeam(mcdpV3(x0, y0, 0), mcdpV3(x1, y1, 0), 0.034, 0.036)
	}
	// Central threaded boss on the arch apex.
	apexY := archY + 0.048
	b.iron.addCylinder(mcdpV3(0, apexY, 0), mcdpV3(0, 1, 0), 0.036, 0.055, 16, true)

	// Slatted beechwood/oak press basket on the drip pan.
	basketBaseY := panY + 0.014
	basketR := 0.135
	basketH := 0.255
	mcdpAddSlattedTub(b, mcdpV3(0, basketBaseY, 0), basketR, basketH, 16)

	// Natural burlap press liner peeking inside + wooden follower disc + iron thrust plate.
	b.burlap.addCylinder(mcdpV3(0, basketBaseY+basketH*0.46, 0), mcdpV3(0, 1, 0), basketR-0.016, basketH*0.84, 16, true)
	pressDiscY := basketBaseY + basketH - 0.012
	b.oak.addCylinder(mcdpV3(0, pressDiscY, 0), mcdpV3(0, 1, 0), basketR-0.014, 0.024, 16, true)
	b.iron.addCylinder(mcdpV3(0, pressDiscY+0.020, 0), mcdpV3(0, 1, 0), 0.044, 0.018, 14, true)

	// Central threaded screw & T-bar press handle with turned oak grips.
	screwBot := pressDiscY + 0.025
	screwTop := apexY + 0.125
	mcdpAddThreadedScrew(b.iron, mcdpV3(0, screwBot, 0), screwTop-screwBot, 0.014, 16)
	b.iron.addCylinder(mcdpV3(0, screwTop+0.012, 0), mcdpV3(0, 1, 0), 0.026, 0.032, 12, true)
	b.iron.addCylinder(mcdpV3(0, screwTop+0.014, 0), mcdpV3(1, 0, 0), 0.010, 0.26, 10, true)
	b.oak.addCylinder(mcdpV3(-0.155, screwTop+0.014, 0), mcdpV3(1, 0, 0), 0.016, 0.075, 12, true)
	b.oak.addCylinder(mcdpV3(0.155, screwTop+0.014, 0), mcdpV3(1, 0, 0), 0.016, 0.075, 12, true)

	if withApples {
		// Ceramic pitcher directly under the front drip pan spout.
		mcdpAddCiderJug(b, mcdpV3(0, 0, panR+0.10), 0.165)

		// Small cluster of glossy red and green orchard apples beside the tripod base.
		positions := []mcdpVec3{
			mcdpV3(-0.22, 0.036, 0.12),
			mcdpV3(-0.16, 0.035, 0.18),
			mcdpV3(-0.24, 0.034, 0.04),
			mcdpV3(0.21, 0.035, 0.13),
			mcdpV3(0.17, 0.033, 0.19),
		}
		for i, p := range positions {
			r := 0.033 + rng.float64()*0.006
			p.y = r * 0.92
			target := b.appleRed
			if i%3 == 1 {
				target = b.appleGreen
			}
			mcdpAddApple(target, b.oak, p, r)
		}
	}
}

// -----------------------------------------------------------------------------
// Reusable Architectural & Prop Sub-Assemblies
// -----------------------------------------------------------------------------

func mcdpAddSlattedTub(b *mcdpSceneBuffers, baseCenter mcdpVec3, radius, height float64, staves int) {
	// Circular slatted wooden staves with narrow drainage gaps between them.
	staveCirc := 2 * math.Pi * radius / float64(staves)
	staveW := staveCirc * 0.78
	staveThick := 0.018
	for i := 0; i < staves; i++ {
		ang := float64(i) * (2 * math.Pi / float64(staves))
		cx := baseCenter.x + math.Cos(ang)*(radius-staveThick*0.5)
		cz := baseCenter.z + math.Sin(ang)*(radius-staveThick*0.5)
		b.oak.addBoxRotY(mcdpV3(cx, baseCenter.y+height*0.5, cz), staveThick, height, staveW, -ang)
	}
	// Recessed wooden bottom disc.
	b.oak.addCylinder(mcdpV3(baseCenter.x, baseCenter.y+0.012, baseCenter.z), mcdpV3(0, 1, 0), radius-0.014, 0.022, 20, true)

	// Two forged black cast-iron hoops with bolted tension lugs.
	for _, frac := range []float64{0.22, 0.78} {
		hy := baseCenter.y + height*frac
		b.iron.addTorus(mcdpV3(baseCenter.x, hy, baseCenter.z), radius+0.004, 0.010, 28, 8)
		// Tension lug + bolt on front-right.
		lugAng := math.Pi * 0.25
		lx := baseCenter.x + math.Cos(lugAng)*(radius+0.016)
		lz := baseCenter.z + math.Sin(lugAng)*(radius+0.016)
		b.iron.addBoxRotY(mcdpV3(lx, hy, lz), 0.026, 0.024, 0.024, -lugAng)
	}
}

func mcdpAddThreadedScrew(dst *mcdpSubmesh, base mcdpVec3, length, radius float64, rings int) {
	// Core shaft.
	dst.addCylinder(mcdpV3(base.x, base.y+length*0.5, base.z), mcdpV3(0, 1, 0), radius*0.82, length, 14, true)
	// Raised acme thread rings along the shaft.
	if rings < 2 {
		return
	}
	pitch := length / float64(rings)
	for i := 0; i < rings; i++ {
		y := base.y + (float64(i)+0.5)*pitch
		dst.addTorus(mcdpV3(base.x, y, base.z), radius*0.88, radius*0.24, 16, 6)
	}
}

func mcdpAddHopper(b *mcdpSceneBuffers, baseCenter mcdpVec3, botW, botD, topW, topD, height float64) {
	wall := 0.026
	// Four sloped trapezoid wall planks (front, back, left, right) approximated cleanly with sloped beams/boxes.
	// Build each side as a clean tapered prism wall using 8 corners.
	hbW, hbD := botW*0.5, botD*0.5
	htW, htD := topW*0.5, topD*0.5
	y0 := baseCenter.y
	y1 := baseCenter.y + height

	// Front (+Z) wall
	mcdpAddSlopedWall(b.redwood,
		mcdpV3(baseCenter.x-hbW, y0, baseCenter.z+hbD),
		mcdpV3(baseCenter.x+hbW, y0, baseCenter.z+hbD),
		mcdpV3(baseCenter.x+htW, y1, baseCenter.z+htD),
		mcdpV3(baseCenter.x-htW, y1, baseCenter.z+htD),
		wall)
	// Back (-Z) wall
	mcdpAddSlopedWall(b.redwood,
		mcdpV3(baseCenter.x+hbW, y0, baseCenter.z-hbD),
		mcdpV3(baseCenter.x-hbW, y0, baseCenter.z-hbD),
		mcdpV3(baseCenter.x-htW, y1, baseCenter.z-htD),
		mcdpV3(baseCenter.x+htW, y1, baseCenter.z-htD),
		wall)
	// Right (+X) wall
	mcdpAddSlopedWall(b.redwood,
		mcdpV3(baseCenter.x+hbW, y0, baseCenter.z+hbD),
		mcdpV3(baseCenter.x+hbW, y0, baseCenter.z-hbD),
		mcdpV3(baseCenter.x+htW, y1, baseCenter.z-htD),
		mcdpV3(baseCenter.x+htW, y1, baseCenter.z+htD),
		wall)
	// Left (-X) wall
	mcdpAddSlopedWall(b.redwood,
		mcdpV3(baseCenter.x-hbW, y0, baseCenter.z-hbD),
		mcdpV3(baseCenter.x-hbW, y0, baseCenter.z+hbD),
		mcdpV3(baseCenter.x-htW, y1, baseCenter.z+htD),
		mcdpV3(baseCenter.x-htW, y1, baseCenter.z-htD),
		wall)

	// Oak top rim collar framing the hopper opening.
	b.oak.addBox(mcdpV3(baseCenter.x, y1+0.012, baseCenter.z+htD), topW+0.04, 0.026, 0.036)
	b.oak.addBox(mcdpV3(baseCenter.x, y1+0.012, baseCenter.z-htD), topW+0.04, 0.026, 0.036)
	b.oak.addBox(mcdpV3(baseCenter.x+htW, y1+0.012, baseCenter.z), 0.036, 0.026, topD+0.04)
	b.oak.addBox(mcdpV3(baseCenter.x-htW, y1+0.012, baseCenter.z), 0.036, 0.026, topD+0.04)
}

func mcdpAddSlopedWall(dst *mcdpSubmesh, p0, p1, p2, p3 mcdpVec3, thickness float64) {
	// Compute outward normal of quad (p0, p1, p2, p3).
	n := p1.sub(p0).cross(p3.sub(p0)).norm()
	if n.len() < 1e-9 {
		return
	}
	off := n.mul(thickness * 0.5)
	f0, f1, f2, f3 := p0.add(off), p1.add(off), p2.add(off), p3.add(off)
	b0, b1, b2, b3 := p0.sub(off), p1.sub(off), p2.sub(off), p3.sub(off)

	dst.addQuad(f0, f1, f2, f3)
	dst.addQuad(b1, b0, b3, b2)
	dst.addQuad(b0, b1, f1, f0)
	dst.addQuad(b2, b3, f3, f2)
	dst.addQuad(b3, b0, f0, f3)
	dst.addQuad(b1, b2, f2, f1)
}

func mcdpAddFlywheel(b *mcdpSceneBuffers, center mcdpVec3, radius float64, spokes int) {
	// Cast-iron outer rim in the YZ plane (axis along +X).
	b.iron.addTorusX(center, radius, 0.024, 32, 10)
	// Central hub.
	b.iron.addCylinder(center, mcdpV3(1, 0, 0), 0.044, 0.056, 16, true)
	// Radial spokes.
	for i := 0; i < spokes; i++ {
		ang := float64(i) * (2 * math.Pi / float64(spokes))
		p0 := center.add(mcdpV3(0, math.Cos(ang)*0.035, math.Sin(ang)*0.035))
		p1 := center.add(mcdpV3(0, math.Cos(ang)*(radius-0.015), math.Sin(ang)*(radius-0.015)))
		b.iron.addBeam(p0, p1, 0.022, 0.026)
	}
	// Turned oak crank handle protruding along +X near the rim.
	crankPos := center.add(mcdpV3(0.085, radius*0.76, 0))
	b.iron.addCylinder(center.add(mcdpV3(0.025, radius*0.76, 0)), mcdpV3(1, 0, 0), 0.012, 0.05, 10, true)
	b.oak.addCylinder(crankPos, mcdpV3(1, 0, 0), 0.019, 0.11, 12, true)
}

func mcdpAddSlattedRack(dst *mcdpSubmesh, center mcdpVec3, size, height float64, alongX bool) {
	const slats = 9
	slatThick := height * 0.60
	tieThick := height * 0.40
	step := size / float64(slats)
	slatW := step * 0.68

	for i := 0; i < slats; i++ {
		off := -size*0.5 + (float64(i)+0.5)*step
		if alongX {
			dst.addBox(mcdpV3(center.x, center.y+tieThick*0.5, center.z+off), size, slatThick, slatW)
		} else {
			dst.addBox(mcdpV3(center.x+off, center.y+tieThick*0.5, center.z), slatW, slatThick, size)
		}
	}
	// Three perpendicular cross-cleats underneath.
	for _, off := range []float64{-size * 0.36, 0, size * 0.36} {
		if alongX {
			dst.addBox(mcdpV3(center.x+off, center.y-slatThick*0.5, center.z), 0.028, tieThick, size*0.96)
		} else {
			dst.addBox(mcdpV3(center.x, center.y-slatThick*0.5, center.z+off), size*0.96, tieThick, 0.028)
		}
	}
}

func mcdpAddBurlapCheese(dst *mcdpSubmesh, center mcdpVec3, width, height float64) {
	// Bulging pressed pomace square with rounded edges (central slab + 4 cylindrical side bolsters).
	inner := width * 0.86
	r := height * 0.48
	dst.addBox(center, inner, height, inner)
	dst.addCylinder(mcdpV3(center.x, center.y, center.z+inner*0.5), mcdpV3(1, 0, 0), r, inner, 10, true)
	dst.addCylinder(mcdpV3(center.x, center.y, center.z-inner*0.5), mcdpV3(1, 0, 0), r, inner, 10, true)
	dst.addCylinder(mcdpV3(center.x+inner*0.5, center.y, center.z), mcdpV3(0, 0, 1), r, inner, 10, true)
	dst.addCylinder(mcdpV3(center.x-inner*0.5, center.y, center.z), mcdpV3(0, 0, 1), r, inner, 10, true)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			dst.addSphere(mcdpV3(center.x+sx*inner*0.5, center.y, center.z+sz*inner*0.5), r, 8, 10)
		}
	}
}

func mcdpAddCiderJug(b *mcdpSceneBuffers, baseCenter mcdpVec3, height float64) {
	// Turned stoneware cider jug profile (normalized radius vs height fraction).
	rScale := height * 0.34
	profile := [][2]float64{
		{0.00, 0.00},
		{0.68, 0.00},
		{0.82, 0.14},
		{1.00, 0.38},
		{0.96, 0.56},
		{0.68, 0.74},
		{0.34, 0.84},
		{0.30, 0.93},
		{0.38, 0.97},
		{0.34, 1.00},
		{0.20, 1.00},
	}
	pts := make([][2]float64, len(profile))
	for i, p := range profile {
		pts[i] = [2]float64{p[0] * rScale, p[1] * height}
	}
	b.ceramic.addLathe(baseCenter, pts, 20)

	// Cork stopper in the jug neck.
	b.oak.addCylinder(mcdpV3(baseCenter.x, baseCenter.y+height*1.02, baseCenter.z), mcdpV3(0, 1, 0), rScale*0.24, height*0.07, 10, true)

	// Curved ceramic strap handle on the +X shoulder-to-neck side.
	const hSegs = 8
	for i := 0; i < hSegs; i++ {
		t0 := float64(i) / float64(hSegs)
		t1 := float64(i+1) / float64(hSegs)
		a0 := -math.Pi*0.45 + t0*math.Pi*0.95
		a1 := -math.Pi*0.45 + t1*math.Pi*0.95
		p0 := mcdpV3(baseCenter.x+rScale*(0.58+0.44*math.Cos(a0)), baseCenter.y+height*(0.76+0.15*math.Sin(a0)), baseCenter.z)
		p1 := mcdpV3(baseCenter.x+rScale*(0.58+0.44*math.Cos(a1)), baseCenter.y+height*(0.76+0.15*math.Sin(a1)), baseCenter.z)
		b.ceramic.addBeam(p0, p1, rScale*0.14, rScale*0.16)
	}
}

func mcdpAddCiderKeg(b *mcdpSceneBuffers, baseCenter mcdpVec3, radius, height float64) {
	// Low timber cradle chocks under the upright keg.
	b.oak.addBox(mcdpV3(baseCenter.x-radius*0.6, baseCenter.y+0.02, baseCenter.z), 0.045, 0.04, radius*1.6)
	b.oak.addBox(mcdpV3(baseCenter.x+radius*0.6, baseCenter.y+0.02, baseCenter.z), 0.045, 0.04, radius*1.6)

	kegBase := mcdpV3(baseCenter.x, baseCenter.y+0.04, baseCenter.z)
	// Bilged oak barrel lathe profile.
	profile := [][2]float64{
		{0.00, 0.00},
		{radius * 0.84, 0.00},
		{radius * 0.94, height * 0.22},
		{radius * 1.00, height * 0.50},
		{radius * 0.94, height * 0.78},
		{radius * 0.84, height},
		{0.00, height},
	}
	b.oak.addLathe(kegBase, profile, 22)

	// Four forged iron barrel hoops.
	hoops := [][2]float64{
		{0.08, radius * 0.88},
		{0.28, radius * 0.96},
		{0.72, radius * 0.96},
		{0.92, radius * 0.88},
	}
	for _, h := range hoops {
		b.iron.addTorus(mcdpV3(kegBase.x, kegBase.y+height*h[0], kegBase.z), h[1]+0.004, 0.008, 24, 8)
	}
	// Wooden catch funnel on top of the keg.
	funnelBase := mcdpV3(kegBase.x, kegBase.y+height, kegBase.z)
	b.oak.addLathe(funnelBase, [][2]float64{
		{0.018, 0.00},
		{0.022, 0.03},
		{0.075, 0.095},
		{0.068, 0.095},
		{0.016, 0.03},
	}, 16)
}

func mcdpAddWickerBasket(b *mcdpSceneBuffers, baseCenter mcdpVec3, botR, topR, height float64) {
	// Tapered basket body using lathe with woven horizontal rib ridges.
	const ribs = 9
	pts := make([][2]float64, 0, ribs*2+4)
	pts = append(pts, [2]float64{0, 0}, [2]float64{botR, 0})
	for i := 0; i < ribs; i++ {
		t0 := float64(i) / float64(ribs)
		tMid := (float64(i) + 0.5) / float64(ribs)
		r0 := botR + (topR-botR)*t0
		rMid := botR + (topR-botR)*tMid + 0.007
		pts = append(pts, [2]float64{r0, height * t0})
		pts = append(pts, [2]float64{rMid, height * tMid})
	}
	pts = append(pts, [2]float64{topR, height}, [2]float64{topR - 0.018, height}, [2]float64{botR - 0.018, 0.02}, [2]float64{0, 0.02})
	b.wicker.addLathe(baseCenter, pts, 22)

	// Thick rolled wicker rim and two side rope/wicker handles.
	b.wicker.addTorus(mcdpV3(baseCenter.x, baseCenter.y+height, baseCenter.z), topR-0.006, 0.014, 24, 8)
	for _, sx := range []float64{-1, 1} {
		b.wicker.addTorusX(mcdpV3(baseCenter.x+sx*(topR+0.006), baseCenter.y+height-0.012, baseCenter.z), 0.032, 0.009, 14, 6)
	}
}

func mcdpAddAppleMound(b *mcdpSceneBuffers, rng *mcdpRNG, center mcdpVec3, radius float64, count int) {
	// Golden-angle spiral mound of glossy red & green orchard apples.
	const goldenAngle = 2.399963229728653
	for i := 0; i < count; i++ {
		frac := (float64(i) + 0.5) / float64(count)
		rDist := radius * 0.85 * math.Sqrt(frac)
		ang := float64(i)*goldenAngle + rng.float64()*0.35
		appleR := 0.031 + rng.float64()*0.006
		domeY := (1.0 - frac*0.75) * radius * 0.34
		pos := mcdpV3(
			center.x+math.Cos(ang)*rDist,
			center.y+domeY,
			center.z+math.Sin(ang)*rDist,
		)
		target := b.appleRed
		if rng.float64() < 0.34 {
			target = b.appleGreen
		}
		mcdpAddApple(target, b.oak, pos, appleR)
	}
}

func mcdpAddApple(fruitDst, stemDst *mcdpSubmesh, center mcdpVec3, radius float64) {
	// Slightly oblate orchard apple body + tiny wooden stem.
	fruitDst.addEllipsoid(center, radius, radius*0.90, radius, 8, 12)
	stemDst.addCylinder(mcdpV3(center.x, center.y+radius*0.94, center.z), mcdpV3(0.15, 1, 0.08).norm(), radius*0.09, radius*0.36, 6, true)
}

// -----------------------------------------------------------------------------
// Geometry Primitives & Submesh Builder
// -----------------------------------------------------------------------------

type mcdpVec3 struct {
	x, y, z float64
}

func mcdpV3(x, y, z float64) mcdpVec3 {
	return mcdpVec3{x: x, y: y, z: z}
}

func (v mcdpVec3) add(o mcdpVec3) mcdpVec3 { return mcdpVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mcdpVec3) sub(o mcdpVec3) mcdpVec3 { return mcdpVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mcdpVec3) mul(s float64) mcdpVec3  { return mcdpVec3{v.x * s, v.y * s, v.z * s} }
func (v mcdpVec3) dot(o mcdpVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mcdpVec3) len() float64            { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v mcdpVec3) cross(o mcdpVec3) mcdpVec3 {
	return mcdpVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mcdpVec3) norm() mcdpVec3 {
	l := v.len()
	if l < 1e-12 {
		return mcdpVec3{0, 1, 0}
	}
	return mcdpVec3{v.x / l, v.y / l, v.z / l}
}

func mcdpOrthoBasis(axis mcdpVec3) (mcdpVec3, mcdpVec3) {
	a := axis.norm()
	ref := mcdpV3(0, 1, 0)
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = mcdpV3(1, 0, 0)
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

type mcdpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcdpSubmesh) addVert(pos, norm mcdpVec3, u, v float64) uint32 {
	n := norm.norm()
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(pos.x), Y: float32(pos.y), Z: float32(pos.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mcdpSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mcdpSubmesh) addQuad(p0, p1, p2, p3 mcdpVec3) {
	n := p1.sub(p0).cross(p3.sub(p0)).norm()
	i0 := s.addVert(p0, n, 0, 0)
	i1 := s.addVert(p1, n, 1, 0)
	i2 := s.addVert(p2, n, 1, 1)
	i3 := s.addVert(p3, n, 0, 1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mcdpSubmesh) addBox(center mcdpVec3, sx, sy, sz float64) {
	s.addBoxBasis(center, mcdpV3(1, 0, 0), mcdpV3(0, 1, 0), mcdpV3(0, 0, 1), sx, sy, sz)
}

func (s *mcdpSubmesh) addBoxRotY(center mcdpVec3, sx, sy, sz, angle float64) {
	c, sn := math.Cos(angle), math.Sin(angle)
	ax := mcdpV3(c, 0, -sn)
	ay := mcdpV3(0, 1, 0)
	az := mcdpV3(sn, 0, c)
	s.addBoxBasis(center, ax, ay, az, sx, sy, sz)
}

func (s *mcdpSubmesh) addBeam(p0, p1 mcdpVec3, w, h float64) {
	d := p1.sub(p0)
	length := d.len()
	if length < 1e-6 {
		return
	}
	dir := d.mul(1.0 / length)
	u, v := mcdpOrthoBasis(dir)
	mid := p0.add(p1).mul(0.5)
	s.addBoxBasis(mid, u, v, dir, w, h, length)
}

func (s *mcdpSubmesh) addBoxBasis(center, ax, ay, az mcdpVec3, sx, sy, sz float64) {
	hx := ax.mul(sx * 0.5)
	hy := ay.mul(sy * 0.5)
	hz := az.mul(sz * 0.5)

	c000 := center.sub(hx).sub(hy).sub(hz)
	c100 := center.add(hx).sub(hy).sub(hz)
	c110 := center.add(hx).add(hy).sub(hz)
	c010 := center.sub(hx).add(hy).sub(hz)
	c001 := center.sub(hx).sub(hy).add(hz)
	c101 := center.add(hx).sub(hy).add(hz)
	c111 := center.add(hx).add(hy).add(hz)
	c011 := center.sub(hx).add(hy).add(hz)

	// +Z, -Z, +X, -X, +Y, -Y faces (all outward CCW).
	s.addQuad(c001, c101, c111, c011)
	s.addQuad(c100, c000, c010, c110)
	s.addQuad(c101, c100, c110, c111)
	s.addQuad(c000, c001, c011, c010)
	s.addQuad(c011, c111, c110, c010)
	s.addQuad(c000, c100, c101, c001)
}

func (s *mcdpSubmesh) addCylinder(center, axis mcdpVec3, radius, length float64, segs int, capEnds bool) {
	if segs < 3 || radius <= 0 || length <= 0 {
		return
	}
	a := axis.norm()
	u, v := mcdpOrthoBasis(a)
	half := length * 0.5
	botCenter := center.sub(a.mul(half))
	topCenter := center.add(a.mul(half))

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		uf := float64(i) / float64(segs)
		ang := 2 * math.Pi * uf
		radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		s.addVert(botCenter.add(radial.mul(radius)), radial, uf, 0)
		s.addVert(topCenter.add(radial.mul(radius)), radial, uf, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.addTri(i0, i2, i3)
		s.addTri(i0, i3, i1)
	}

	if !capEnds {
		return
	}
	// Top cap (+a)
	topC := s.addVert(topCenter, a, 0.5, 0.5)
	topRing := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		c, sn := math.Cos(ang), math.Sin(ang)
		pos := topCenter.add(u.mul(c * radius)).add(v.mul(sn * radius))
		s.addVert(pos, a, 0.5+0.5*c, 0.5+0.5*sn)
	}
	for i := 0; i < segs; i++ {
		s.addTri(topC, topRing+uint32(i), topRing+uint32(i+1))
	}

	// Bottom cap (-a)
	negA := a.mul(-1)
	botC := s.addVert(botCenter, negA, 0.5, 0.5)
	botRing := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		c, sn := math.Cos(ang), math.Sin(ang)
		pos := botCenter.add(u.mul(c * radius)).add(v.mul(sn * radius))
		s.addVert(pos, negA, 0.5+0.5*c, 0.5+0.5*sn)
	}
	for i := 0; i < segs; i++ {
		s.addTri(botC, botRing+uint32(i+1), botRing+uint32(i))
	}
}

func (s *mcdpSubmesh) addTorus(center mcdpVec3, majorR, minorR float64, majSegs, minSegs int) {
	s.addTorusBasis(center, mcdpV3(1, 0, 0), mcdpV3(0, 0, 1), mcdpV3(0, 1, 0), majorR, minorR, majSegs, minSegs)
}

func (s *mcdpSubmesh) addTorusX(center mcdpVec3, majorR, minorR float64, majSegs, minSegs int) {
	s.addTorusBasis(center, mcdpV3(0, 1, 0), mcdpV3(0, 0, 1), mcdpV3(1, 0, 0), majorR, minorR, majSegs, minSegs)
}

func (s *mcdpSubmesh) addTorusBasis(center, uAxis, vAxis, nAxis mcdpVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 3 || minSegs < 3 {
		return
	}
	baseIdx := uint32(len(s.positions))
	stride := uint32(minSegs + 1)
	for i := 0; i <= majSegs; i++ {
		uf := float64(i) / float64(majSegs)
		theta := 2 * math.Pi * uf
		radial := uAxis.mul(math.Cos(theta)).add(vAxis.mul(math.Sin(theta)))
		ringCenter := center.add(radial.mul(majorR))
		for j := 0; j <= minSegs; j++ {
			vf := float64(j) / float64(minSegs)
			phi := 2 * math.Pi * vf
			n := radial.mul(math.Cos(phi)).add(nAxis.mul(math.Sin(phi))).norm()
			pos := ringCenter.add(n.mul(minorR))
			s.addVert(pos, n, uf, vf)
		}
	}
	for i := 0; i < majSegs; i++ {
		row0 := baseIdx + uint32(i)*stride
		row1 := row0 + stride
		for j := 0; j < minSegs; j++ {
			i0 := row0 + uint32(j)
			i1 := i0 + 1
			i2 := row1 + uint32(j)
			i3 := i2 + 1
			s.addTri(i0, i2, i1)
			s.addTri(i1, i2, i3)
		}
	}
}

func (s *mcdpSubmesh) addLathe(baseCenter mcdpVec3, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nPts := len(profile)
	// Compute per-profile-point smooth 2D outward normals.
	pNorms := make([][2]float64, nPts)
	for i := 0; i < nPts; i++ {
		var dr, dy float64
		if i > 0 {
			dr += profile[i][0] - profile[i-1][0]
			dy += profile[i][1] - profile[i-1][1]
		}
		if i < nPts-1 {
			dr += profile[i+1][0] - profile[i][0]
			dy += profile[i+1][1] - profile[i][1]
		}
		nr, ny := dy, -dr
		l := math.Sqrt(nr*nr + ny*ny)
		if l < 1e-9 {
			nr, ny = 1, 0
		} else {
			nr /= l
			ny /= l
		}
		pNorms[i] = [2]float64{nr, ny}
	}

	baseIdx := uint32(len(s.positions))
	stride := uint32(segs + 1)
	for pi, pt := range profile {
		r, y := pt[0], pt[1]
		vf := float64(pi) / float64(nPts-1)
		nr, ny := pNorms[pi][0], pNorms[pi][1]
		for si := 0; si <= segs; si++ {
			uf := float64(si) / float64(segs)
			ang := 2 * math.Pi * uf
			c, sn := math.Cos(ang), math.Sin(ang)
			pos := mcdpV3(baseCenter.x+r*c, baseCenter.y+y, baseCenter.z+r*sn)
			n := mcdpV3(nr*c, ny, nr*sn).norm()
			s.addVert(pos, n, uf, vf)
		}
	}
	for pi := 0; pi < nPts-1; pi++ {
		row0 := baseIdx + uint32(pi)*stride
		row1 := row0 + stride
		for si := 0; si < segs; si++ {
			i0 := row0 + uint32(si)
			i1 := i0 + 1
			i2 := row1 + uint32(si)
			i3 := i2 + 1
			if profile[pi][0] > 1e-6 {
				s.addTri(i0, i2, i1)
			}
			if profile[pi+1][0] > 1e-6 {
				s.addTri(i1, i2, i3)
			}
		}
	}
}

func (s *mcdpSubmesh) addSphere(center mcdpVec3, radius float64, stacks, slices int) {
	s.addEllipsoid(center, radius, radius, radius, stacks, slices)
}

func (s *mcdpSubmesh) addEllipsoid(center mcdpVec3, rx, ry, rz float64, stacks, slices int) {
	if stacks < 2 || slices < 3 {
		return
	}
	baseIdx := uint32(len(s.positions))
	stride := uint32(slices + 1)
	for st := 0; st <= stacks; st++ {
		vf := float64(st) / float64(stacks)
		phi := math.Pi * vf
		sp, cp := math.Sin(phi), math.Cos(phi)
		for sl := 0; sl <= slices; sl++ {
			uf := float64(sl) / float64(slices)
			theta := 2 * math.Pi * uf
			ct, stn := math.Cos(theta), math.Sin(theta)
			pos := mcdpV3(
				center.x+rx*sp*ct,
				center.y+ry*cp,
				center.z+rz*sp*stn,
			)
			n := mcdpV3(sp*ct/rx, cp/ry, sp*stn/rz).norm()
			s.addVert(pos, n, uf, vf)
		}
	}
	for st := 0; st < stacks; st++ {
		row0 := baseIdx + uint32(st)*stride
		row1 := row0 + stride
		for sl := 0; sl < slices; sl++ {
			i0 := row0 + uint32(sl)
			i1 := i0 + 1
			i2 := row1 + uint32(sl)
			i3 := i2 + 1
			if st > 0 {
				s.addTri(i0, i1, i2)
			}
			if st < stacks-1 {
				s.addTri(i1, i3, i2)
			}
		}
	}
}

func mcdpGroundAndFit(subs []*mcdpSubmesh, targetW, targetD, targetH float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, sub := range subs {
		for _, p := range sub.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}

	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ
	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5

	sx, sy, sz := 1.0, 1.0, 1.0
	if targetW > 0 && curW > 1e-9 {
		sx = targetW / curW
	}
	if targetH > 0 && curH > 1e-9 {
		sy = targetH / curH
	}
	if targetD > 0 && curD > 1e-9 {
		sz = targetD / curD
	}
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6

	for _, sub := range subs {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			if nonUniform {
				n := sub.normals[i]
				nn := mcdpV3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz).norm()
				sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG and Utilities
// -----------------------------------------------------------------------------

type mcdpRNG struct {
	state uint64
}

func mcdpNewRNG(seed int64) *mcdpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcdpRNG{state: s}
}

func (r *mcdpRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcdpRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mcdpSRGB(r, g, b uint8) [3]float32 {
	return [3]float32{
		float32(mcdpSRGBToLinear(float64(r) / 255.0)),
		float32(mcdpSRGBToLinear(float64(g) / 255.0)),
		float32(mcdpSRGBToLinear(float64(b) / 255.0)),
	}
}

func mcdpSRGBToLinear(c float64) float64 {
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

func mcdpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcdpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcdpCleanZero(v[0]), mcdpCleanZero(v[1]), mcdpCleanZero(v[2])}
}

func mcdpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcdpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshciderpress-*.tmp")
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
