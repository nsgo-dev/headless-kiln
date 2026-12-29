package meshcr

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
	mcrptDefaultStyle = "lobster"
	mcrptDefaultSeed  = int64(1)
	mcrptMinDim       = 0.15
	mcrptMaxDim       = 10.0
)

var MeshcrabtrapCommand = &clikit.Command{
	Name:    "meshcrabtrap",
	Summary: "Generate procedural harbor fishing trap prop GLBs (lobster, kingcrab, creel)",
	Define:  mcrptDefine,
}

type mcrptOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Buoy   bool
	Rope   bool
	Seed   int64
}

type mcrptReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Buoy      bool       `json:"buoy"`
	Rope      bool       `json:"rope"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcrptResult struct {
	clikit.Result
	mcrptReport
}

func mcrptDefaultDims(style string) (width, depth, height float64, ok bool) {
	switch style {
	case "lobster":
		return 1.05, 0.62, 0.42, true
	case "kingcrab":
		return 1.40, 1.40, 0.72, true
	case "creel":
		return 0.76, 0.76, 0.46, true
	default:
		return 0, 0, 0, false
	}
}

func mcrptDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		buoy    bool
		rope    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcrptDefaultStyle, "trap `style`: lobster, kingcrab, or creel")
	fs.Float64Var(&width, "width", 0, "trap width along X in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "trap depth along Z in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "trap body height along Y in `metres` (0 uses style default)")
	fs.BoolVar(&buoy, "buoy", true, "include painted marker buoy or inflatable fender resting on the trap")
	fs.BoolVar(&rope, "rope", true, "include coiled hemp haul line and bridle harness")
	fs.Int64Var(&seed, "seed", mcrptDefaultSeed, "deterministic PRNG `seed` for slat, rope, and ballast variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh crabtrap takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh crabtrap needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		defW, defD, defH, ok := mcrptDefaultDims(style)
		if !ok {
			return clikit.Usagef("-style must be lobster, kingcrab, or creel, got %q", style)
		}

		w, err := mcrptResolveDim("-width", width, defW)
		if err != nil {
			return err
		}
		d, err := mcrptResolveDim("-depth", depth, defD)
		if err != nil {
			return err
		}
		h, err := mcrptResolveDim("-height", height, defH)
		if err != nil {
			return err
		}

		opts := mcrptOptions{
			Style:  style,
			Width:  w,
			Depth:  d,
			Height: h,
			Buoy:   buoy,
			Rope:   rope,
			Seed:   seed,
		}

		built, rep, err := mcrptBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh crabtrap: export glb: %w", err)
		}

		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh crabtrap: mkdir: %w", err)
		}
		if err := mcrptWriteFileAtomic(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh crabtrap: write %s: %w", outPath, err)
		}

		rep.Output = outPath
		rep.Bytes = len(glbBytes)

		doc := mcrptResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcrabtrap"},
			mcrptReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, buoy=%t, rope=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Buoy, rep.Rope,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcrptResolveDim(flagName string, val, defVal float64) (float64, error) {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, clikit.Usagef("%s must be finite, got %v", flagName, val)
	}
	if val == 0 {
		return defVal, nil
	}
	if val < mcrptMinDim || val > mcrptMaxDim {
		return 0, clikit.Usagef("%s must be 0 or in [%.2f, %.1f], got %v", flagName, mcrptMinDim, mcrptMaxDim, val)
	}
	return val, nil
}

func mcrptWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcrabtrap-*.tmp")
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

// mcrptRNG is a deterministic splitmix64 PRNG for organic jitter.
type mcrptRNG struct {
	state uint64
}

func mcrptNewRNG(seed int64) *mcrptRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcrptRNG{state: s}
}

func (r *mcrptRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrptRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mcrptRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mcrptSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mcrptMeshSet struct {
	oak        *mcrptSubmesh
	steel      *mcrptSubmesh
	wicker     *mcrptSubmesh
	rope       *mcrptSubmesh
	buoyRed    *mcrptSubmesh
	buoyWhite  *mcrptSubmesh
	buoyOrange *mcrptSubmesh
	ballast    *mcrptSubmesh
}

func mcrptNewMeshSet() *mcrptMeshSet {
	return &mcrptMeshSet{
		oak:        &mcrptSubmesh{},
		steel:      &mcrptSubmesh{},
		wicker:     &mcrptSubmesh{},
		rope:       &mcrptSubmesh{},
		buoyRed:    &mcrptSubmesh{},
		buoyWhite:  &mcrptSubmesh{},
		buoyOrange: &mcrptSubmesh{},
		ballast:    &mcrptSubmesh{},
	}
}

func mcrptBuild(opts mcrptOptions) (*scenemodel.Built, mcrptReport, error) {
	rng := mcrptNewRNG(opts.Seed)
	ms := mcrptNewMeshSet()

	switch opts.Style {
	case "lobster":
		mcrptBuildLobster(ms, opts, rng)
	case "kingcrab":
		mcrptBuildKingCrab(ms, opts, rng)
	case "creel":
		mcrptBuildCreel(ms, opts, rng)
	default:
		return nil, mcrptReport{}, fmt.Errorf("gen mesh crabtrap: unsupported style %q", opts.Style)
	}

	allSubs := []*mcrptSubmesh{
		ms.oak, ms.steel, ms.wicker, ms.rope,
		ms.buoyRed, ms.buoyWhite, ms.buoyOrange, ms.ballast,
	}

	// Ground mesh precisely at y = 0.
	minY := math.Inf(1)
	for _, sm := range allSubs {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	// Distinct PBR materials in linear RGB.
	entries := []struct {
		sm  *mcrptSubmesh
		mat scenemodel.Material
	}{
		{
			sm: ms.oak,
			mat: scenemodel.Material{
				Name:      "crabtrap_oak_lath",
				BaseColor: math3d.Vec4{X: 0.34, Y: 0.27, Z: 0.19, W: 1},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			sm: ms.steel,
			mat: scenemodel.Material{
				Name:      "crabtrap_rusted_steel",
				BaseColor: math3d.Vec4{X: 0.19, Y: 0.12, Z: 0.085, W: 1},
				Roughness: 0.62,
				Metallic:  0.78,
			},
		},
		{
			sm: ms.wicker,
			mat: scenemodel.Material{
				Name:      "crabtrap_wicker",
				BaseColor: math3d.Vec4{X: 0.32, Y: 0.22, Z: 0.11, W: 1},
				Roughness: 0.85,
				Metallic:  0.02,
			},
		},
		{
			sm: ms.rope,
			mat: scenemodel.Material{
				Name:      "crabtrap_hemp_rope",
				BaseColor: math3d.Vec4{X: 0.38, Y: 0.30, Z: 0.18, W: 1},
				Roughness: 0.92,
				Metallic:  0.01,
			},
		},
		{
			sm: ms.buoyRed,
			mat: scenemodel.Material{
				Name:      "crabtrap_buoy_red",
				BaseColor: math3d.Vec4{X: 0.58, Y: 0.065, Z: 0.045, W: 1},
				Roughness: 0.42,
				Metallic:  0.04,
			},
		},
		{
			sm: ms.buoyWhite,
			mat: scenemodel.Material{
				Name:      "crabtrap_buoy_white",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.74, Z: 0.69, W: 1},
				Roughness: 0.44,
				Metallic:  0.03,
			},
		},
		{
			sm: ms.buoyOrange,
			mat: scenemodel.Material{
				Name:      "crabtrap_buoy_orange",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.22, Z: 0.03, W: 1},
				Roughness: 0.36,
				Metallic:  0.04,
			},
		},
		{
			sm: ms.ballast,
			mat: scenemodel.Material{
				Name:      "crabtrap_ballast_brick",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.105, Z: 0.10, W: 1},
				Roughness: 0.90,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	totalVerts := 0
	totalTris := 0

	bmin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bmax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, e := range entries {
		if len(e.sm.positions) == 0 || len(e.sm.indices) == 0 {
			continue
		}
		for _, p := range e.sm.positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < bmin[0] {
				bmin[0] = px
			}
			if py < bmin[1] {
				bmin[1] = py
			}
			if pz < bmin[2] {
				bmin[2] = pz
			}
			if px > bmax[0] {
				bmax[0] = px
			}
			if py > bmax[1] {
				bmax[1] = py
			}
			if pz > bmax[2] {
				bmax[2] = pz
			}
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   authorwinding.FaceOutward(e.sm.positions, e.sm.normals, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	if len(parts) == 0 {
		return nil, mcrptReport{}, fmt.Errorf("gen mesh crabtrap: generated empty mesh for style %q", opts.Style)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("crabtrap")
	if err := root.AddChild(node); err != nil {
		return nil, mcrptReport{}, fmt.Errorf("gen mesh crabtrap: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"crabtrap": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "crabtrap",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mcrptReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Buoy:      opts.Buoy,
		Rope:      opts.Rope,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bmin,
		BoundsMax: bmax,
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: New England Wooden Slatted Lobster Trap ("lobster")
// ---------------------------------------------------------------------------

func mcrptBuildLobster(ms *mcrptMeshSet, opts mcrptOptions, rng *mcrptRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	halfW := W * 0.5
	halfD := D * 0.5

	// 1. Flat timber bottom runners (skids) running along X.
	runnerH := math.Max(0.022, H*0.065)
	runnerW := math.Max(0.036, D*0.075)
	runnerZ := halfD - runnerW*0.55
	for _, sign := range []float64{-1, 1} {
		mcrptAddAxisBox(ms.oak,
			math3d.Vec3{X: 0, Y: float32(runnerH * 0.5), Z: float32(sign * runnerZ)},
			math3d.Vec3{X: float32(W), Y: float32(runnerH), Z: float32(runnerW)},
		)
	}
	// Center keel runner for structural stiffness.
	mcrptAddAxisBox(ms.oak,
		math3d.Vec3{X: 0, Y: float32(runnerH * 0.5), Z: 0},
		math3d.Vec3{X: float32(W * 0.96), Y: float32(runnerH * 0.85), Z: float32(runnerW * 0.85)},
	)

	// 2. Transverse oak floor planks resting on top of the runners.
	floorThick := math.Max(0.014, H*0.04)
	floorY := runnerH + floorThick*0.5
	plankCount := 9
	plankSpan := W - 0.04
	plankPitch := plankSpan / float64(plankCount)
	plankW := plankPitch * 0.78
	for i := 0; i < plankCount; i++ {
		px := -plankSpan*0.5 + (float64(i)+0.5)*plankPitch
		jitterZ := rng.rangeF(-0.004, 0.004)
		mcrptAddAxisBox(ms.oak,
			math3d.Vec3{X: float32(px), Y: float32(floorY), Z: float32(jitterZ)},
			math3d.Vec3{X: float32(plankW), Y: float32(floorThick), Z: float32(D * 0.98)},
		)
	}
	deckTop := runnerH + floorThick

	// 3. Three curved oak bows (left end, center parlor divider, right end).
	bowThickX := math.Max(0.022, W*0.026)
	bowThickR := math.Max(0.020, H*0.055)
	archBaseY := deckTop
	archRise := math.Max(0.12, H-archBaseY)
	archHalfZ := halfD - bowThickR*0.5

	bowXs := []float64{-halfW + bowThickX*0.7, 0.0, halfW - bowThickX*0.7}
	for _, bx := range bowXs {
		mcrptAddLobsterBow(ms.oak, bx, archBaseY, archHalfZ, archRise, bowThickX, bowThickR, 18)
	}

	// Base corner sill rails linking the bows on both sides.
	sillH := math.Max(0.024, H*0.06)
	sillW := math.Max(0.020, D*0.036)
	for _, sign := range []float64{-1, 1} {
		mcrptAddAxisBox(ms.oak,
			math3d.Vec3{X: 0, Y: float32(deckTop + sillH*0.5), Z: float32(sign * (halfD - sillW*0.5))},
			math3d.Vec3{X: float32(W), Y: float32(sillH), Z: float32(sillW)},
		)
	}

	// 4. Longitudinal slatted oak laths wrapping over the arched bows.
	lathThick := math.Max(0.011, H*0.028)
	lathWidth := math.Max(0.030, D*0.062)
	// Place laths at angles from 12 deg to 168 deg around the arch.
	lathCount := 11
	for i := 0; i < lathCount; i++ {
		t := float64(i) / float64(lathCount-1)
		theta := (0.08 + 0.84*t) * math.Pi // 0 = +Z side, pi/2 = top, pi = -Z side
		cz := archHalfZ * math.Cos(theta)
		cy := archBaseY + archRise*math.Sin(theta)

		// Outward normal of the ellipse (z = a cos t, y = b sin t) is (b cos t, a sin t).
		nz := archRise * math.Cos(theta)
		ny := archHalfZ * math.Sin(theta)
		nLen := math.Hypot(nz, ny)
		nz /= nLen
		ny /= nLen

		// Tangent along the arch curve in YZ plane.
		tz := -ny
		ty := nz

		// Position lath slightly outside the bow outer surface.
		offset := bowThickR*0.5 + lathThick*0.52
		lz := cz + nz*offset
		ly := cy + ny*offset

		// Skip a short entry gap on lower side laths in the kitchen section (x < 0)
		// to make room for the twin side funnel entry rings.
		isEntryBand := (i == 1 || i == 2 || i == lathCount-2 || i == lathCount-3)
		if isEntryBand {
			// Split into parlor lath (x in [0, halfW]) and narrow end stub.
			parlorLen := halfW + bowThickX*0.5
			parlorCenter := halfW*0.5 - bowThickX*0.25
			mcrptAddOrientedBox(ms.oak,
				math3d.Vec3{X: float32(parlorCenter), Y: float32(ly), Z: float32(lz)},
				math3d.Vec3{X: 1, Y: 0, Z: 0},
				math3d.Vec3{X: 0, Y: float32(ny), Z: float32(nz)},
				math3d.Vec3{X: 0, Y: float32(ty), Z: float32(tz)},
				parlorLen, lathThick, lathWidth,
			)
		} else {
			jitterX := rng.rangeF(-0.005, 0.005)
			mcrptAddOrientedBox(ms.oak,
				math3d.Vec3{X: float32(jitterX), Y: float32(ly), Z: float32(lz)},
				math3d.Vec3{X: 1, Y: 0, Z: 0},
				math3d.Vec3{X: 0, Y: float32(ny), Z: float32(nz)},
				math3d.Vec3{X: 0, Y: float32(ty), Z: float32(tz)},
				W+0.01, lathThick, lathWidth,
			)
		}

		// Rusted iron nail heads where lath meets each bow.
		nailR := math.Max(0.004, lathThick*0.35)
		for _, bx := range bowXs {
			if isEntryBand && bx < -0.05 {
				continue
			}
			p0 := math3d.Vec3{X: float32(bx), Y: float32(ly + ny*lathThick*0.45), Z: float32(lz + nz*lathThick*0.45)}
			p1 := math3d.Vec3{X: float32(bx), Y: float32(ly + ny*(lathThick*0.65+0.003)), Z: float32(lz + nz*(lathThick*0.65+0.003))}
			mcrptAddCylinder(ms.steel, p0, p1, nailR, 6, true)
		}
	}

	// 5. End vertical slats closing both ends (x = -halfW and x = +halfW).
	endSlatW := math.Max(0.028, D*0.055)
	endSlatT := math.Max(0.011, W*0.012)
	endSlats := 5
	for _, endSign := range []float64{-1, 1} {
		ex := endSign * (halfW - endSlatT*0.5)
		for i := 0; i < endSlats; i++ {
			frac := -0.72 + 1.44*float64(i)/float64(endSlats-1)
			ez := frac * archHalfZ
			cosT := ez / archHalfZ
			if math.Abs(cosT) >= 0.98 {
				continue
			}
			topY := archBaseY + archRise*math.Sqrt(1-cosT*cosT) - bowThickR*0.2
			slatH := topY - deckTop
			if slatH <= 0.04 {
				continue
			}
			mcrptAddAxisBox(ms.oak,
				math3d.Vec3{X: float32(ex), Y: float32(deckTop + slatH*0.5), Z: float32(ez)},
				math3d.Vec3{X: float32(endSlatT), Y: float32(slatH), Z: float32(endSlatW)},
			)
		}
	}

	// 6. Hinged top trapdoor hatch frame & rusted iron strap hinges on the crown.
	hatchX := halfW * 0.46
	hatchLen := halfW * 0.72
	hatchY := archBaseY + archRise + bowThickR*0.5 + lathThick + 0.006
	for _, zOff := range []float64{-0.06, 0.06} {
		mcrptAddAxisBox(ms.steel,
			math3d.Vec3{X: float32(hatchX - hatchLen*0.35), Y: float32(hatchY), Z: float32(zOff)},
			math3d.Vec3{X: 0.065, Y: 0.006, Z: 0.016},
		)
	}
	// Wooden toggle latch button on opposite edge of top hatch.
	mcrptAddAxisBox(ms.oak,
		math3d.Vec3{X: float32(hatchX + hatchLen*0.36), Y: float32(hatchY + 0.007), Z: 0},
		math3d.Vec3{X: 0.024, Y: 0.014, Z: 0.065},
	)

	// 7. Twin funnel entry netting rings ("heads") on +Z and -Z flanks of kitchen chamber,
	// plus internal parlor funnel heading across the center bow.
	kitchenX := -halfW * 0.50
	funnelY := deckTop + archRise*0.38
	outerR := math.Min(archRise*0.36, halfW*0.34)
	innerR := outerR * 0.44

	for _, sideSign := range []float64{-1, 1} {
		outerCenter := math3d.Vec3{X: float32(kitchenX), Y: float32(funnelY), Z: float32(sideSign * (halfD - 0.01))}
		innerCenter := math3d.Vec3{X: float32(kitchenX + 0.04), Y: float32(funnelY + 0.02), Z: float32(sideSign * (halfD * 0.28))}
		mcrptAddNetFunnel(ms.rope, ms.oak, outerCenter, innerCenter, outerR, innerR, 14, 10)
	}
	// Internal parlor funnel leading from kitchen across center bow into parlor.
	parlorOuter := math3d.Vec3{X: float32(-0.02), Y: float32(funnelY), Z: 0}
	parlorInner := math3d.Vec3{X: float32(halfW * 0.36), Y: float32(funnelY + 0.03), Z: 0}
	mcrptAddNetFunnel(ms.rope, ms.oak, parlorOuter, parlorInner, outerR*0.92, innerR*0.95, 12, 8)

	// 8. Interior stone ballast bricks resting on the floor planks.
	brickL := math.Min(0.21, W*0.21)
	brickW := math.Min(0.10, D*0.18)
	brickH := math.Min(0.058, H*0.15)
	brickPositions := [][2]float64{
		{-halfW * 0.22, -halfD * 0.20},
		{halfW * 0.32, halfD * 0.22},
	}
	for _, bp := range brickPositions {
		yaw := rng.rangeF(-0.18, 0.18)
		u := math3d.Vec3{X: float32(math.Cos(yaw)), Y: 0, Z: float32(math.Sin(yaw))}
		v := math3d.Vec3{X: 0, Y: 1, Z: 0}
		w := math3d.Vec3{X: float32(-math.Sin(yaw)), Y: 0, Z: float32(math.Cos(yaw))}
		mcrptAddOrientedBox(ms.ballast,
			math3d.Vec3{X: float32(bp[0]), Y: float32(deckTop + brickH*0.5), Z: float32(bp[1])},
			u, v, w, brickL, brickH, brickW,
		)
	}

	crownY := archBaseY + archRise + bowThickR*0.5 + lathThick

	// 9. Coiled hemp haul rope resting on top of the trap & bridle tie to front runner.
	if opts.Rope {
		coilCenter := math3d.Vec3{X: float32(-halfW * 0.30), Y: float32(crownY + 0.012), Z: 0}
		coilOuterR := math.Min(halfD*0.44, halfW*0.36)
		mcrptAddRopeCoil(ms.rope, coilCenter, coilOuterR*0.42, coilOuterR, 0.011, 4.2, 2, rng)

		// Bridle line from corner runner up to the rope coil.
		bridlePts := []math3d.Vec3{
			{X: float32(-halfW), Y: float32(runnerH + 0.02), Z: float32(runnerZ)},
			{X: float32(-halfW - 0.03), Y: float32(H * 0.52), Z: float32(halfD * 0.55)},
			{X: float32(-halfW * 0.65), Y: float32(crownY + 0.016), Z: float32(halfD * 0.18)},
			{X: float32(-halfW * 0.30), Y: float32(crownY + 0.022), Z: 0},
		}
		mcrptAddTubePath(ms.rope, bridlePts, 0.009, 8, false)
	}

	// 10. Painted red-and-white foam marker buoy resting on top of the trap.
	if opts.Buoy {
		buoyLen := math.Min(0.32, W*0.32)
		buoyR := buoyLen * 0.25
		buoyYaw := 0.35 + rng.rangeF(-0.18, 0.18)
		buoyTilt := 0.14
		axis := mcrptNormalize(math3d.Vec3{
			X: float32(math.Cos(buoyYaw) * math.Cos(buoyTilt)),
			Y: float32(math.Sin(buoyTilt)),
			Z: float32(math.Sin(buoyYaw) * math.Cos(buoyTilt)),
		})
		buoyCenter := math3d.Vec3{
			X: float32(halfW * 0.30),
			Y: float32(crownY + buoyR*0.86),
			Z: float32(rng.rangeF(-0.03, 0.03)),
		}
		mcrptAddLobsterBuoy(ms.buoyRed, ms.buoyWhite, ms.oak, ms.rope, buoyCenter, axis, buoyLen, buoyR)
	}
}

func mcrptAddLobsterBow(sm *mcrptSubmesh, xPos, baseY, halfZ, rise, thickX, thickR float64, segs int) {
	halfTX := thickX * 0.5
	halfTR := thickR * 0.5
	for i := 0; i < segs; i++ {
		t0 := math.Pi * float64(i) / float64(segs)
		t1 := math.Pi * float64(i+1) / float64(segs)
		tm := 0.5 * (t0 + t1)

		z0, y0 := halfZ*math.Cos(t0), baseY+rise*math.Sin(t0)
		z1, y1 := halfZ*math.Cos(t1), baseY+rise*math.Sin(t1)
		segLen := math.Hypot(z1-z0, y1-y0)
		if segLen < 1e-6 {
			continue
		}
		tz := (z1 - z0) / segLen
		ty := (y1 - y0) / segLen
		// Outward radial normal in YZ plane.
		nz := rise * math.Cos(tm)
		ny := halfZ * math.Sin(tm)
		nLen := math.Hypot(nz, ny)
		nz /= nLen
		ny /= nLen

		center := math3d.Vec3{
			X: float32(xPos),
			Y: float32(0.5 * (y0 + y1)),
			Z: float32(0.5 * (z0 + z1)),
		}
		mcrptAddOrientedBox(sm, center,
			math3d.Vec3{X: 1, Y: 0, Z: 0},
			math3d.Vec3{X: 0, Y: float32(ny), Z: float32(nz)},
			math3d.Vec3{X: 0, Y: float32(ty), Z: float32(tz)},
			halfTX*2, halfTR*2, segLen*1.06,
		)
	}
}

func mcrptAddLobsterBuoy(redSM, whiteSM, woodSM, ropeSM *mcrptSubmesh, center, axis math3d.Vec3, length, maxR float64) {
	// Spindle foam buoy: upper half painted red, lower half painted white, wooden dowel stick through center.
	redProf := [][2]float64{
		{0.001, length * 0.50},
		{maxR * 0.42, length * 0.44},
		{maxR * 0.80, length * 0.30},
		{maxR * 0.98, length * 0.12},
		{maxR * 1.00, 0.0},
	}
	whiteProf := [][2]float64{
		{maxR * 1.00, 0.0},
		{maxR * 0.96, -length * 0.14},
		{maxR * 0.78, -length * 0.32},
		{maxR * 0.44, -length * 0.46},
		{maxR * 0.24, -length * 0.50},
	}
	mcrptAddLatheAxis(redSM, center, axis, redProf, 14)
	mcrptAddLatheAxis(whiteSM, center, axis, whiteProf, 14)

	// Wooden spindle stick protruding from the lower end of the buoy.
	stickStart := mcrptAddVec(center, mcrptScaleVec(axis, -length*0.48))
	stickEnd := mcrptAddVec(center, mcrptScaleVec(axis, -length*0.86))
	mcrptAddCylinder(woodSM, stickStart, stickEnd, maxR*0.16, 8, true)

	// Small rope eye loop at the end of the spindle stick.
	u, _ := mcrptOrthoBasis(axis)
	loopCenter := mcrptAddVec(stickEnd, mcrptScaleVec(axis, -0.015))
	loopPts := make([]math3d.Vec3, 12)
	for i := 0; i < 12; i++ {
		ang := 2 * math.Pi * float64(i) / 12.0
		p := mcrptAddVec(loopCenter, mcrptScaleVec(axis, 0.022*math.Cos(ang)))
		p = mcrptAddVec(p, mcrptScaleVec(u, 0.022*math.Sin(ang)))
		loopPts[i] = p
	}
	mcrptAddTubePath(ropeSM, loopPts, 0.0055, 6, true)
}

// ---------------------------------------------------------------------------
// Style 2: Bering Sea Heavy Steel King-Crab Pot ("kingcrab")
// ---------------------------------------------------------------------------

func mcrptBuildKingCrab(ms *mcrptMeshSet, opts mcrptOptions, rng *mcrptRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	halfW := W * 0.5
	halfD := D * 0.5

	barR := math.Max(0.015, math.Min(W, H)*0.024)
	wireR := math.Max(0.0045, barR*0.30)
	baseY := barR

	// 1. Heavy welded rectangular rebar frame (12 outer edges).
	corners := [8]math3d.Vec3{
		{X: float32(-halfW), Y: float32(baseY), Z: float32(-halfD)},
		{X: float32(halfW), Y: float32(baseY), Z: float32(-halfD)},
		{X: float32(halfW), Y: float32(baseY), Z: float32(halfD)},
		{X: float32(-halfW), Y: float32(baseY), Z: float32(halfD)},
		{X: float32(-halfW), Y: float32(H), Z: float32(-halfD)},
		{X: float32(halfW), Y: float32(H), Z: float32(-halfD)},
		{X: float32(halfW), Y: float32(H), Z: float32(halfD)},
		{X: float32(-halfW), Y: float32(H), Z: float32(halfD)},
	}
	edges := [][2]int{
		{0, 1}, {1, 2}, {2, 3}, {3, 0}, // bottom perimeter
		{4, 5}, {5, 6}, {6, 7}, {7, 4}, // top perimeter
		{0, 4}, {1, 5}, {2, 6}, {3, 7}, // corner posts
	}
	for _, e := range edges {
		mcrptAddCylinder(ms.steel, corners[e[0]], corners[e[1]], barR, 8, true)
	}

	// Cross-braced corner rebar gussets and mid-height perimeter stiffener bar.
	gussetLen := math.Min(H*0.34, math.Min(W, D)*0.22)
	for i := 0; i < 4; i++ {
		bot := corners[i]
		top := corners[i+4]
		sx := float32(1)
		if bot.X > 0 {
			sx = -1
		}
		sz := float32(1)
		if bot.Z > 0 {
			sz = -1
		}
		// Top corner diagonal braces along X and Z.
		mcrptAddCylinder(ms.steel,
			math3d.Vec3{X: top.X, Y: top.Y - float32(gussetLen), Z: top.Z},
			math3d.Vec3{X: top.X + sx*float32(gussetLen), Y: top.Y, Z: top.Z},
			barR*0.72, 6, true,
		)
		mcrptAddCylinder(ms.steel,
			math3d.Vec3{X: top.X, Y: top.Y - float32(gussetLen), Z: top.Z},
			math3d.Vec3{X: top.X, Y: top.Y, Z: top.Z + sz*float32(gussetLen)},
			barR*0.72, 6, true,
		)
	}
	// Bottom floor crossbars supporting the heavy pot.
	for _, frac := range []float64{-0.33, 0.33} {
		mcrptAddCylinder(ms.steel,
			math3d.Vec3{X: float32(frac * W), Y: float32(baseY), Z: float32(-halfD)},
			math3d.Vec3{X: float32(frac * W), Y: float32(baseY), Z: float32(halfD)},
			barR*0.78, 6, true,
		)
		mcrptAddCylinder(ms.steel,
			math3d.Vec3{X: float32(-halfW), Y: float32(baseY), Z: float32(frac * D)},
			math3d.Vec3{X: float32(halfW), Y: float32(baseY), Z: float32(frac * D)},
			barR*0.78, 6, true,
		)
	}

	// 2. Wire mesh grid panels on roof, floor, and walls.
	gridColsX := 8
	gridColsZ := 8
	gridRowsY := 4

	// Roof and floor wire grids.
	for _, yVal := range []float64{baseY + wireR, H - wireR} {
		for i := 1; i < gridColsX; i++ {
			px := -halfW + W*float64(i)/float64(gridColsX)
			mcrptAddCylinder(ms.steel,
				math3d.Vec3{X: float32(px), Y: float32(yVal), Z: float32(-halfD)},
				math3d.Vec3{X: float32(px), Y: float32(yVal), Z: float32(halfD)},
				wireR, 5, false,
			)
		}
		for j := 1; j < gridColsZ; j++ {
			pz := -halfD + D*float64(j)/float64(gridColsZ)
			mcrptAddCylinder(ms.steel,
				math3d.Vec3{X: float32(-halfW), Y: float32(yVal), Z: float32(pz)},
				math3d.Vec3{X: float32(halfW), Y: float32(yVal), Z: float32(pz)},
				wireR, 5, false,
			)
		}
	}

	// Front (-Z) wall full mesh grid.
	for i := 1; i < gridColsX; i++ {
		px := -halfW + W*float64(i)/float64(gridColsX)
		mcrptAddCylinder(ms.steel,
			math3d.Vec3{X: float32(px), Y: float32(baseY), Z: float32(-halfD)},
			math3d.Vec3{X: float32(px), Y: float32(H), Z: float32(-halfD)},
			wireR, 5, false,
		)
	}
	for r := 1; r < gridRowsY; r++ {
		py := baseY + (H-baseY)*float64(r)/float64(gridRowsY)
		mcrptAddCylinder(ms.steel,
			math3d.Vec3{X: float32(-halfW), Y: float32(py), Z: float32(-halfD)},
			math3d.Vec3{X: float32(halfW), Y: float32(py), Z: float32(-halfD)},
			wireR, 5, false,
		)
	}

	// 3. Hinged side bait/unloading door on +Z wall.
	doorW := W * 0.52
	doorH := (H - baseY) * 0.72
	doorBot := baseY + (H-baseY)*0.14
	doorTop := doorBot + doorH
	doorHalfW := doorW * 0.5
	doorZ := halfD + barR*0.35

	// +Z wall mesh outside the door frame.
	for i := 1; i < gridColsX; i++ {
		px := -halfW + W*float64(i)/float64(gridColsX)
		if math.Abs(px) < doorHalfW-0.02 {
			continue
		}
		mcrptAddCylinder(ms.steel,
			math3d.Vec3{X: float32(px), Y: float32(baseY), Z: float32(halfD)},
			math3d.Vec3{X: float32(px), Y: float32(H), Z: float32(halfD)},
			wireR, 5, false,
		)
	}
	for r := 1; r < gridRowsY; r++ {
		py := baseY + (H-baseY)*float64(r)/float64(gridRowsY)
		mcrptAddCylinder(ms.steel,
			math3d.Vec3{X: float32(-halfW), Y: float32(py), Z: float32(halfD)},
			math3d.Vec3{X: float32(-doorHalfW), Y: float32(py), Z: float32(halfD)},
			wireR, 5, false,
		)
		mcrptAddCylinder(ms.steel,
			math3d.Vec3{X: float32(doorHalfW), Y: float32(py), Z: float32(halfD)},
			math3d.Vec3{X: float32(halfW), Y: float32(py), Z: float32(halfD)},
			wireR, 5, false,
		)
	}

	// Door perimeter rebar frame + mesh infill + hinge barrels + latch handle.
	d0 := math3d.Vec3{X: float32(-doorHalfW), Y: float32(doorBot), Z: float32(doorZ)}
	d1 := math3d.Vec3{X: float32(doorHalfW), Y: float32(doorBot), Z: float32(doorZ)}
	d2 := math3d.Vec3{X: float32(doorHalfW), Y: float32(doorTop), Z: float32(doorZ)}
	d3 := math3d.Vec3{X: float32(-doorHalfW), Y: float32(doorTop), Z: float32(doorZ)}
	mcrptAddCylinder(ms.steel, d0, d1, barR*0.75, 6, true)
	mcrptAddCylinder(ms.steel, d1, d2, barR*0.75, 6, true)
	mcrptAddCylinder(ms.steel, d2, d3, barR*0.75, 6, true)
	mcrptAddCylinder(ms.steel, d3, d0, barR*0.75, 6, true)
	// Door inner mesh bars.
	for i := 1; i <= 4; i++ {
		px := -doorHalfW + doorW*float64(i)/5.0
		mcrptAddCylinder(ms.steel,
			math3d.Vec3{X: float32(px), Y: float32(doorBot), Z: float32(doorZ)},
			math3d.Vec3{X: float32(px), Y: float32(doorTop), Z: float32(doorZ)},
			wireR, 5, false,
		)
	}
	for r := 1; r <= 2; r++ {
		py := doorBot + doorH*float64(r)/3.0
		mcrptAddCylinder(ms.steel,
			math3d.Vec3{X: float32(-doorHalfW), Y: float32(py), Z: float32(doorZ)},
			math3d.Vec3{X: float32(doorHalfW), Y: float32(py), Z: float32(doorZ)},
			wireR, 5, false,
		)
	}
	// Two heavy hinge barrels along the left edge of the door.
	for _, frac := range []float64{0.25, 0.75} {
		hy := doorBot + doorH*frac
		mcrptAddCylinder(ms.steel,
			math3d.Vec3{X: float32(-doorHalfW), Y: float32(hy - 0.03), Z: float32(doorZ + 0.008)},
			math3d.Vec3{X: float32(-doorHalfW), Y: float32(hy + 0.03), Z: float32(doorZ + 0.008)},
			barR*0.95, 8, true,
		)
	}
	// Latch clasp bar on the right edge of the door.
	mcrptAddAxisBox(ms.steel,
		math3d.Vec3{X: float32(doorHalfW + 0.015), Y: float32(doorBot + doorH*0.5), Z: float32(doorZ + 0.014)},
		math3d.Vec3{X: 0.045, Y: 0.075, Z: 0.022},
	)

	// 4. Opposing tunnel entry chutes on -X and +X walls.
	tunnelHalfZ := D * 0.26
	tunnelBot := baseY + (H-baseY)*0.16
	tunnelTop := baseY + (H-baseY)*0.76
	innerHalfZ := D * 0.16
	innerBot := baseY + (H-baseY)*0.34
	innerTop := baseY + (H-baseY)*0.62
	tunnelDepth := W * 0.24

	for _, sideSign := range []float64{-1, 1} {
		xOut := sideSign * halfW
		xIn := sideSign * (halfW - tunnelDepth)

		// Side wall wire mesh flanking the tunnel opening.
		for j := 1; j < gridColsZ; j++ {
			pz := -halfD + D*float64(j)/float64(gridColsZ)
			if math.Abs(pz) < tunnelHalfZ-0.02 {
				continue
			}
			mcrptAddCylinder(ms.steel,
				math3d.Vec3{X: float32(xOut), Y: float32(baseY), Z: float32(pz)},
				math3d.Vec3{X: float32(xOut), Y: float32(H), Z: float32(pz)},
				wireR, 5, false,
			)
		}

		// Outer & inner rectangular chute frames.
		o0 := math3d.Vec3{X: float32(xOut), Y: float32(tunnelBot), Z: float32(-tunnelHalfZ)}
		o1 := math3d.Vec3{X: float32(xOut), Y: float32(tunnelBot), Z: float32(tunnelHalfZ)}
		o2 := math3d.Vec3{X: float32(xOut), Y: float32(tunnelTop), Z: float32(tunnelHalfZ)}
		o3 := math3d.Vec3{X: float32(xOut), Y: float32(tunnelTop), Z: float32(-tunnelHalfZ)}

		i0 := math3d.Vec3{X: float32(xIn), Y: float32(innerBot), Z: float32(-innerHalfZ)}
		i1 := math3d.Vec3{X: float32(xIn), Y: float32(innerBot), Z: float32(innerHalfZ)}
		i2 := math3d.Vec3{X: float32(xIn), Y: float32(innerTop), Z: float32(innerHalfZ)}
		i3 := math3d.Vec3{X: float32(xIn), Y: float32(innerTop), Z: float32(-innerHalfZ)}

		for _, seg := range [][2]math3d.Vec3{
			{o0, o1}, {o1, o2}, {o2, o3}, {o3, o0},
			{i0, i1}, {i1, i2}, {i2, i3}, {i3, i0},
			{o0, i0}, {o1, i1}, {o2, i2}, {o3, i3},
		} {
			mcrptAddCylinder(ms.steel, seg[0], seg[1], barR*0.62, 6, true)
		}

		// Sloped twine netting guide lines along the tunnel chute.
		for k := 1; k <= 3; k++ {
			f := float64(k) / 4.0
			zOut := -tunnelHalfZ + 2*tunnelHalfZ*f
			zIn := -innerHalfZ + 2*innerHalfZ*f
			mcrptAddCylinder(ms.rope,
				math3d.Vec3{X: float32(xOut), Y: float32(tunnelBot), Z: float32(zOut)},
				math3d.Vec3{X: float32(xIn), Y: float32(innerBot), Z: float32(zIn)},
				wireR*0.9, 5, false,
			)
			mcrptAddCylinder(ms.rope,
				math3d.Vec3{X: float32(xOut), Y: float32(tunnelTop), Z: float32(zOut)},
				math3d.Vec3{X: float32(xIn), Y: float32(innerTop), Z: float32(zIn)},
				wireR*0.9, 5, false,
			)
		}
	}

	// 5. Interior suspended bait box & bottom ballast weight bar.
	baitCenter := math3d.Vec3{X: 0, Y: float32(baseY + (H-baseY)*0.56), Z: 0}
	mcrptAddCylinder(ms.steel,
		math3d.Vec3{X: 0, Y: float32(H), Z: 0},
		math3d.Vec3{X: 0, Y: baitCenter.Y + 0.08, Z: 0},
		wireR*1.1, 6, false,
	)
	mcrptAddCylinder(ms.ballast,
		math3d.Vec3{X: 0, Y: baitCenter.Y - 0.08, Z: 0},
		math3d.Vec3{X: 0, Y: baitCenter.Y + 0.08, Z: 0},
		math.Min(W, D)*0.055, 10, true,
	)
	// Heavy concrete ballast weight bar clamped on the floor center.
	mcrptAddAxisBox(ms.ballast,
		math3d.Vec3{X: 0, Y: float32(baseY + 0.035), Z: float32(-D * 0.24)},
		math3d.Vec3{X: float32(W * 0.44), Y: 0.06, Z: 0.11},
	)

	// 6. Bridle rope harness & coiled haul line resting on the top deck.
	if opts.Rope {
		apexY := H + math.Min(0.32, H*0.42)
		apex := math3d.Vec3{X: 0, Y: float32(apexY), Z: 0}
		for i := 4; i < 8; i++ {
			c := corners[i]
			mid := mcrptLerpVec(c, apex, 0.5)
			mid.Y -= float32(H * 0.05) // gentle natural rope sag
			mcrptAddTubePath(ms.rope, []math3d.Vec3{c, mid, apex}, 0.012, 8, false)
		}
		// Forged steel master lifting ring at bridle apex.
		ringPts := make([]math3d.Vec3, 14)
		for i := 0; i < 14; i++ {
			ang := 2 * math.Pi * float64(i) / 14.0
			ringPts[i] = math3d.Vec3{
				X: apex.X + float32(0.055*math.Cos(ang)),
				Y: apex.Y + float32(0.055*math.Sin(ang)+0.045),
				Z: apex.Z,
			}
		}
		mcrptAddTubePath(ms.steel, ringPts, 0.011, 8, true)

		// Coiled heavy haul rope resting on top mesh deck.
		coilPos := math3d.Vec3{X: float32(-halfW * 0.36), Y: float32(H + 0.014), Z: float32(halfD * 0.28)}
		coilR := math.Min(W, D) * 0.19
		mcrptAddRopeCoil(ms.rope, coilPos, coilR*0.40, coilR, 0.013, 3.8, 2, rng)
	}

	// 7. Orange inflatable marine fender buoy resting on the top corner of the pot.
	if opts.Buoy {
		buoyR := math.Min(0.18, math.Min(W, D)*0.14)
		buoyCenter := math3d.Vec3{
			X: float32(halfW * 0.42),
			Y: float32(H + buoyR*0.92),
			Z: float32(-halfD * 0.30),
		}
		tiltYaw := 0.55 + rng.rangeF(-0.2, 0.2)
		buoyAxis := mcrptNormalize(math3d.Vec3{
			X: float32(math.Cos(tiltYaw) * 0.45),
			Y: 0.88,
			Z: float32(math.Sin(tiltYaw) * 0.45),
		})
		mcrptAddInflatableBuoy(ms.buoyOrange, ms.steel, buoyCenter, buoyAxis, buoyR)
	}
}

func mcrptAddInflatableBuoy(buoySM, lugSM *mcrptSubmesh, center, axis math3d.Vec3, r float64) {
	// Plump spherical/teardrop marine fender buoy profile.
	prof := [][2]float64{
		{0.001, -r * 0.96},
		{r * 0.48, -r * 0.86},
		{r * 0.84, -r * 0.56},
		{r * 1.00, -r * 0.10},
		{r * 0.97, r * 0.36},
		{r * 0.72, r * 0.74},
		{r * 0.34, r * 0.98},
		{r * 0.22, r * 1.12},
		{0.001, r * 1.16},
	}
	mcrptAddLatheAxis(buoySM, center, axis, prof, 18)

	// Molded rope-eye lug at top of fender buoy.
	u, _ := mcrptOrthoBasis(axis)
	eyeCenter := mcrptAddVec(center, mcrptScaleVec(axis, r*1.24))
	eyePts := make([]math3d.Vec3, 12)
	for i := 0; i < 12; i++ {
		ang := 2 * math.Pi * float64(i) / 12.0
		p := mcrptAddVec(eyeCenter, mcrptScaleVec(axis, r*0.18*math.Cos(ang)))
		p = mcrptAddVec(p, mcrptScaleVec(u, r*0.18*math.Sin(ang)))
		eyePts[i] = p
	}
	mcrptAddTubePath(buoySM, eyePts, r*0.075, 6, true)

	// Small metal shackle clip on the buoy eye.
	shackleCenter := mcrptAddVec(eyeCenter, mcrptScaleVec(u, r*0.20))
	mcrptAddCylinder(lugSM,
		mcrptAddVec(shackleCenter, mcrptScaleVec(axis, -r*0.10)),
		mcrptAddVec(shackleCenter, mcrptScaleVec(axis, r*0.10)),
		r*0.055, 8, true,
	)
}

// ---------------------------------------------------------------------------
// Style 3: Traditional Woven Willow/Wicker Crab & Eel Creel ("creel")
// ---------------------------------------------------------------------------

func mcrptBuildCreel(ms *mcrptMeshSet, opts mcrptOptions, rng *mcrptRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	H := opts.Height

	// Helper returning the basket horizontal radius multiplier at normalized height t in [0, 1].
	// Flat base -> gentle belly bulge -> domed shoulder -> narrow top collar opening.
	profileScale := func(t float64) float64 {
		// Smooth beehive dome profile: starts at 0.80, peaks at 1.0 at t=0.38, tapers to 0.38 at t=1.0.
		if t < 0.38 {
			u := t / 0.38
			return 0.80 + 0.20*math.Sin(u*math.Pi*0.5)
		}
		u := (t - 0.38) / 0.62
		return 0.38 + 0.62*math.Cos(u*math.Pi*0.5)
	}

	reedR := math.Max(0.0065, math.Min(rx, H)*0.022)
	baseRingR := reedR * 2.1
	baseY := baseRingR

	// 1. Thick braided wicker base foot ring resting on y = 0.
	mcrptAddBraidedRing(ms.wicker, baseY, rx*0.80, rz*0.80, baseRingR, 28, 3)

	// Woven radial floor spokes & concentric floor coils closing the bottom.
	floorSpokes := 12
	for i := 0; i < floorSpokes; i++ {
		ang := math.Pi * float64(i) / float64(floorSpokes)
		p0 := math3d.Vec3{
			X: float32(rx * 0.78 * math.Cos(ang)),
			Y: float32(baseY),
			Z: float32(rz * 0.78 * math.Sin(ang)),
		}
		p1 := math3d.Vec3{
			X: float32(-rx * 0.78 * math.Cos(ang)),
			Y: float32(baseY),
			Z: float32(-rz * 0.78 * math.Sin(ang)),
		}
		mcrptAddCylinder(ms.wicker, p0, p1, reedR*0.85, 6, false)
	}
	for _, frac := range []float64{0.25, 0.48, 0.68} {
		mcrptAddEllipticalRing(ms.wicker, baseY+reedR*0.4, rx*frac, rz*frac, reedR*0.85, 22, 0, rng)
	}

	// 2. Vertical willow stakes (structural ribs) curving up the domed silhouette.
	stakeCount := 18
	stakeSteps := 14
	for s := 0; s < stakeCount; s++ {
		ang := 2 * math.Pi * float64(s) / float64(stakeCount)
		pts := make([]math3d.Vec3, stakeSteps+1)
		for k := 0; k <= stakeSteps; k++ {
			t := float64(k) / float64(stakeSteps)
			sc := profileScale(t)
			y := baseY + (H-baseY)*t
			pts[k] = math3d.Vec3{
				X: float32(rx * sc * math.Cos(ang)),
				Y: float32(y),
				Z: float32(rz * sc * math.Sin(ang)),
			}
		}
		mcrptAddTubePath(ms.wicker, pts, reedR*1.05, 6, false)
	}

	// 3. Horizontal woven willow coils undulating slightly in/out around the stakes.
	coilRows := 15
	ringSegs := 32
	for r := 1; r < coilRows; r++ {
		t := float64(r) / float64(coilRows)
		sc := profileScale(t)
		y := baseY + (H-baseY)*t
		phase := float64(r%2) * math.Pi
		pts := make([]math3d.Vec3, ringSegs)
		for i := 0; i < ringSegs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(ringSegs)
			// Over-under weave wave synced to stakeCount.
			weave := 1.0 + 0.018*math.Sin(float64(stakeCount)*ang+phase) + rng.rangeF(-0.004, 0.004)
			pts[i] = math3d.Vec3{
				X: float32(rx * sc * weave * math.Cos(ang)),
				Y: float32(y + rng.rangeF(-0.002, 0.002)),
				Z: float32(rz * sc * weave * math.Sin(ang)),
			}
		}
		mcrptAddTubePath(ms.wicker, pts, reedR*0.95, 6, true)
	}

	// 4. Chunky braided collar rim around the top funnel opening.
	topRX := rx * 0.38
	topRZ := rz * 0.38
	mcrptAddBraidedRing(ms.wicker, H, topRX, topRZ, reedR*2.0, 24, 3)

	// 5. Inward-pointing conical woven funnel throat descending from top rim into basket interior.
	throatDepth := (H - baseY) * 0.44
	throatBotY := H - throatDepth
	throatBotRX := topRX * 0.48
	throatBotRZ := topRZ * 0.48

	// Converging willow tines around the funnel throat.
	tineCount := 14
	for i := 0; i < tineCount; i++ {
		ang := 2 * math.Pi * float64(i) / float64(tineCount)
		pTop := math3d.Vec3{
			X: float32(topRX * math.Cos(ang)),
			Y: float32(H),
			Z: float32(topRZ * math.Sin(ang)),
		}
		pBot := math3d.Vec3{
			X: float32(throatBotRX * math.Cos(ang)),
			Y: float32(throatBotY),
			Z: float32(throatBotRZ * math.Sin(ang)),
		}
		mcrptAddCylinder(ms.wicker, pTop, pBot, reedR*0.72, 5, true)
	}
	// Twine binding rings securing the funnel throat.
	for _, f := range []float64{0.35, 0.72} {
		ry := H - throatDepth*f
		crx := topRX + (throatBotRX-topRX)*f
		crz := topRZ + (throatBotRZ-topRZ)*f
		mcrptAddEllipticalRing(ms.rope, ry, crx, crz, reedR*0.65, 18, 0, rng)
	}

	// Woven side carry/tie loop handle on +X flank.
	handlePts := []math3d.Vec3{
		{X: float32(rx * 0.94), Y: float32(baseY + (H-baseY)*0.55), Z: float32(-rz * 0.16)},
		{X: float32(rx * 1.07), Y: float32(baseY + (H-baseY)*0.52), Z: float32(-rz * 0.08)},
		{X: float32(rx * 1.09), Y: float32(baseY + (H-baseY)*0.50), Z: 0},
		{X: float32(rx * 1.07), Y: float32(baseY + (H-baseY)*0.52), Z: float32(rz * 0.08)},
		{X: float32(rx * 0.94), Y: float32(baseY + (H-baseY)*0.55), Z: float32(rz * 0.16)},
	}
	mcrptAddTubePath(ms.wicker, handlePts, reedR*1.4, 6, false)

	// 6. Interior coastal ballast stones resting on the woven floor.
	stoneR := math.Min(rx, rz) * 0.18
	for _, offset := range [][2]float64{{-0.28, -0.18}, {0.26, 0.22}} {
		sx := rx * offset[0]
		sz := rz * offset[1]
		mcrptAddBallastStone(ms.ballast,
			math3d.Vec3{X: float32(sx), Y: float32(baseY + stoneR*0.55), Z: float32(sz)},
			stoneR*1.15, stoneR*0.58, stoneR*0.92, rng,
		)
	}

	// 7. Coiled hemp haul line resting beside the creel base and tied to the side handle.
	if opts.Rope {
		coilR := math.Min(rx, rz) * 0.42
		coilCenter := math3d.Vec3{
			X: float32(rx*1.02 + coilR*0.85),
			Y: float32(0.011),
			Z: float32(rz * 0.18),
		}
		mcrptAddRopeCoil(ms.rope, coilCenter, coilR*0.38, coilR, 0.010, 3.6, 2, rng)

		// Bitter end tether from side handle down to the rope coil.
		tether := []math3d.Vec3{
			{X: float32(rx * 1.08), Y: float32(baseY + (H-baseY)*0.50), Z: 0},
			{X: float32(rx * 1.18), Y: float32(H * 0.26), Z: float32(rz * 0.08)},
			{X: coilCenter.X - float32(coilR*0.4), Y: 0.025, Z: coilCenter.Z},
		}
		mcrptAddTubePath(ms.rope, tether, 0.0085, 7, false)
	}

	// 8. Compact traditional red-and-white cork/foam marker buoy leaning beside the creel.
	if opts.Buoy {
		buoyLen := math.Min(0.24, H*0.52)
		buoyR := buoyLen * 0.27
		buoyCenter := math3d.Vec3{
			X: float32(-rx * 0.88),
			Y: float32(buoyR * 1.05),
			Z: float32(rz * 0.62),
		}
		buoyAxis := mcrptNormalize(math3d.Vec3{X: 0.35, Y: 0.38, Z: -0.85})
		mcrptAddLobsterBuoy(ms.buoyRed, ms.buoyWhite, ms.wicker, ms.rope, buoyCenter, buoyAxis, buoyLen, buoyR)
	}
}

func mcrptAddBraidedRing(sm *mcrptSubmesh, y, rx, rz, tubeR float64, segs, twists int) {
	// Two intertwined helical strands around the elliptical ring for a braided rim look.
	for strand := 0; strand < 2; strand++ {
		phase := float64(strand) * math.Pi
		pts := make([]math3d.Vec3, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			braidAng := float64(twists)*2*math.Pi*float64(i)/float64(segs) + phase
			rOff := tubeR * 0.42 * math.Cos(braidAng)
			yOff := tubeR * 0.42 * math.Sin(braidAng)
			pts[i] = math3d.Vec3{
				X: float32((rx + rOff) * math.Cos(ang)),
				Y: float32(y + yOff),
				Z: float32((rz + rOff) * math.Sin(ang)),
			}
		}
		mcrptAddTubePath(sm, pts, tubeR*0.64, 6, true)
	}
}

func mcrptAddEllipticalRing(sm *mcrptSubmesh, y, rx, rz, tubeR float64, segs int, jitter float64, rng *mcrptRNG) {
	pts := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		jr := 1.0
		if jitter > 0 {
			jr += rng.rangeF(-jitter, jitter)
		}
		pts[i] = math3d.Vec3{
			X: float32(rx * jr * math.Cos(ang)),
			Y: float32(y),
			Z: float32(rz * jr * math.Sin(ang)),
		}
	}
	mcrptAddTubePath(sm, pts, tubeR, 6, true)
}

func mcrptAddBallastStone(sm *mcrptSubmesh, center math3d.Vec3, rx, ry, rz float64, rng *mcrptRNG) {
	// Faceted cobblestone / ballast stone via a slightly perturbed low-poly ellipsoid.
	rings := 6
	segs := 10
	base := uint32(len(sm.positions))

	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp := math.Sin(phi)
		cp := math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			ct := math.Cos(theta)
			st := math.Sin(theta)
			// Deterministic organic wobble (zero at poles and seam s==segs matches s==0).
			ang := theta
			if s == segs {
				ang = 0
			}
			bump := 1.0 + 0.08*math.Sin(3*ang+phi*2.0)*sp
			px := float64(center.X) + rx*bump*sp*ct
			py := float64(center.Y) + ry*bump*cp
			pz := float64(center.Z) + rz*bump*sp*st
			n := mcrptNormalize(math3d.Vec3{
				X: float32(sp * ct / math.Max(rx, 1e-4)),
				Y: float32(cp / math.Max(ry, 1e-4)),
				Z: float32(sp * st / math.Max(rz, 1e-4)),
			})
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			sm.normals = append(sm.normals, n)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	_ = rng
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := a + 1
			c := a + stride
			d := c + 1
			sm.indices = append(sm.indices, a, b, c, b, d, c)
		}
	}
}

// ---------------------------------------------------------------------------
// Shared Procedural Helpers (Funnel Netting, Rope Coil, Primitives)
// ---------------------------------------------------------------------------

func mcrptAddNetFunnel(ropeSM, ringSM *mcrptSubmesh, outerCenter, innerCenter math3d.Vec3, outerR, innerR float64, strands, ringSegs int) {
	axis := mcrptSubVec(innerCenter, outerCenter)
	length := mcrptVecLen(axis)
	if length < 1e-5 {
		return
	}
	dir := mcrptScaleVec(axis, 1.0/length)
	u, v := mcrptOrthoBasis(dir)

	// Outer & inner entry rings.
	outerPts := make([]math3d.Vec3, ringSegs)
	innerPts := make([]math3d.Vec3, ringSegs)
	for i := 0; i < ringSegs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(ringSegs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		outerPts[i] = mcrptAddVec(outerCenter, mcrptAddVec(mcrptScaleVec(u, outerR*ca), mcrptScaleVec(v, outerR*sa)))
		innerPts[i] = mcrptAddVec(innerCenter, mcrptAddVec(mcrptScaleVec(u, innerR*ca), mcrptScaleVec(v, innerR*sa)))
	}
	mcrptAddTubePath(ringSM, outerPts, 0.0085, 6, true)
	mcrptAddTubePath(ropeSM, innerPts, 0.007, 6, true)

	// Intermediate netting twine ring halfway along the funnel.
	midCenter := mcrptLerpVec(outerCenter, innerCenter, 0.5)
	midR := 0.5 * (outerR + innerR)
	midPts := make([]math3d.Vec3, ringSegs)
	for i := 0; i < ringSegs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(ringSegs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		midPts[i] = mcrptAddVec(midCenter, mcrptAddVec(mcrptScaleVec(u, midR*ca), mcrptScaleVec(v, midR*sa)))
	}
	mcrptAddTubePath(ropeSM, midPts, 0.0042, 5, true)

	// Longitudinal twine strands connecting outer ring to inner throat ring.
	for i := 0; i < strands; i++ {
		ang := 2 * math.Pi * float64(i) / float64(strands)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mcrptAddVec(outerCenter, mcrptAddVec(mcrptScaleVec(u, outerR*ca), mcrptScaleVec(v, outerR*sa)))
		p1 := mcrptAddVec(innerCenter, mcrptAddVec(mcrptScaleVec(u, innerR*ca), mcrptScaleVec(v, innerR*sa)))
		mcrptAddCylinder(ropeSM, p0, p1, 0.0038, 5, false)
	}
}

func mcrptAddRopeCoil(sm *mcrptSubmesh, center math3d.Vec3, innerR, outerR, ropeR, turns float64, layers int, rng *mcrptRNG) {
	if layers < 1 {
		layers = 1
	}
	ptsPerTurn := 16
	totalSteps := int(math.Ceil(turns * float64(ptsPerTurn)))
	if totalSteps < 8 {
		totalSteps = 8
	}
	for layer := 0; layer < layers; layer++ {
		pts := make([]math3d.Vec3, totalSteps+1)
		yBase := float64(center.Y) + float64(layer)*ropeR*1.75
		layerTurns := turns - float64(layer)*0.45
		if layerTurns < 1.5 {
			layerTurns = 1.5
		}
		for i := 0; i <= totalSteps; i++ {
			t := float64(i) / float64(totalSteps)
			ang := t * layerTurns * 2 * math.Pi
			rad := innerR + (outerR-innerR)*t + rng.rangeF(-0.0015, 0.0015)
			pts[i] = math3d.Vec3{
				X: center.X + float32(rad*math.Cos(ang)),
				Y: float32(yBase + rng.rangeF(-0.001, 0.001)),
				Z: center.Z + float32(rad*math.Sin(ang)),
			}
		}
		mcrptAddTubePath(sm, pts, ropeR, 7, false)
	}
}

// ---------------------------------------------------------------------------
// Geometry Primitives (clean outward normals, finite UVs, zero degenerate tris)
// ---------------------------------------------------------------------------

func mcrptAddAxisBox(sm *mcrptSubmesh, center, size math3d.Vec3) {
	mcrptAddOrientedBox(sm, center,
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		float64(size.X), float64(size.Y), float64(size.Z),
	)
}

func mcrptAddOrientedBox(sm *mcrptSubmesh, center, u, v, w math3d.Vec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	u = mcrptNormalize(u)
	v = mcrptNormalize(v)
	w = mcrptNormalize(w)

	// 8 corners of the oriented box.
	pt := func(fx, fy, fz float64) math3d.Vec3 {
		return math3d.Vec3{
			X: center.X + float32(fx*hx)*u.X + float32(fy*hy)*v.X + float32(fz*hz)*w.X,
			Y: center.Y + float32(fx*hx)*u.Y + float32(fy*hy)*v.Y + float32(fz*hz)*w.Y,
			Z: center.Z + float32(fx*hx)*u.Z + float32(fy*hy)*v.Z + float32(fz*hz)*w.Z,
		}
	}

	addQuad := func(p0, p1, p2, p3, n math3d.Vec3, uLen, vLen float64) {
		base := uint32(len(sm.positions))
		sm.positions = append(sm.positions, p0, p1, p2, p3)
		sm.normals = append(sm.normals, n, n, n, n)
		sm.uvs = append(sm.uvs,
			math3d.Vec2{X: 0, Y: 0},
			math3d.Vec2{X: float32(uLen), Y: 0},
			math3d.Vec2{X: float32(uLen), Y: float32(vLen)},
			math3d.Vec2{X: 0, Y: float32(vLen)},
		)
		sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
	}

	nu := mcrptScaleVec(u, -1)
	nv := mcrptScaleVec(v, -1)
	nw := mcrptScaleVec(w, -1)

	// +U, -U, +V, -V, +W, -W faces with CCW outward winding.
	addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), u, sz, sy)
	addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), nu, sz, sy)
	addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), v, sx, sz)
	addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), nv, sx, sz)
	addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), w, sx, sy)
	addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), nw, sx, sy)
}

func mcrptAddCylinder(sm *mcrptSubmesh, a, b math3d.Vec3, radius float64, segs int, capped bool) {
	axis := mcrptSubVec(b, a)
	length := mcrptVecLen(axis)
	if length < 1e-6 || radius <= 1e-6 || segs < 3 {
		return
	}
	dir := mcrptScaleVec(axis, 1.0/length)
	u, v := mcrptOrthoBasis(dir)

	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mcrptNormalize(mcrptAddVec(mcrptScaleVec(u, ca), mcrptScaleVec(v, sa)))
		off := mcrptScaleVec(n, radius)
		pA := mcrptAddVec(a, off)
		pB := mcrptAddVec(b, off)

		sm.positions = append(sm.positions, pA, pB)
		sm.normals = append(sm.normals, n, n)
		sm.uvs = append(sm.uvs,
			math3d.Vec2{X: float32(frac), Y: 0},
			math3d.Vec2{X: float32(frac), Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sm.indices = append(sm.indices, i0, i2, i1, i1, i2, i3)
	}

	if capped {
		// Bottom cap (normal = -dir)
		negDir := mcrptScaleVec(dir, -1)
		cBot := uint32(len(sm.positions))
		sm.positions = append(sm.positions, a)
		sm.normals = append(sm.normals, negDir)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			off := mcrptAddVec(mcrptScaleVec(u, radius*ca), mcrptScaleVec(v, radius*sa))
			sm.positions = append(sm.positions, mcrptAddVec(a, off))
			sm.normals = append(sm.normals, negDir)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cBot, cBot+1+uint32(i+1), cBot+1+uint32(i))
		}

		// Top cap (normal = +dir)
		cTop := uint32(len(sm.positions))
		sm.positions = append(sm.positions, b)
		sm.normals = append(sm.normals, dir)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			off := mcrptAddVec(mcrptScaleVec(u, radius*ca), mcrptScaleVec(v, radius*sa))
			sm.positions = append(sm.positions, mcrptAddVec(b, off))
			sm.normals = append(sm.normals, dir)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cTop, cTop+1+uint32(i), cTop+1+uint32(i+1))
		}
	}
}

func mcrptAddTubePath(sm *mcrptSubmesh, pts []math3d.Vec3, radius float64, segs int, closed bool) {
	n := len(pts)
	if n < 2 || radius <= 1e-6 || segs < 3 {
		return
	}

	ringCount := n
	if closed {
		ringCount = n + 1
	}

	// Compute parallel-transport frames along the polyline so tube never twists sharply.
	tangents := make([]math3d.Vec3, ringCount)
	for i := 0; i < n; i++ {
		var t math3d.Vec3
		if closed {
			prev := pts[(i-1+n)%n]
			next := pts[(i+1)%n]
			t = mcrptSubVec(next, prev)
		} else if i == 0 {
			t = mcrptSubVec(pts[1], pts[0])
		} else if i == n-1 {
			t = mcrptSubVec(pts[n-1], pts[n-2])
		} else {
			t = mcrptSubVec(pts[i+1], pts[i-1])
		}
		if mcrptVecLen(t) < 1e-6 {
			t = math3d.Vec3{X: 0, Y: 1, Z: 0}
		}
		tangents[i] = mcrptNormalize(t)
	}
	if closed {
		tangents[n] = tangents[0]
	}

	us := make([]math3d.Vec3, ringCount)
	vs := make([]math3d.Vec3, ringCount)
	us[0], vs[0] = mcrptOrthoBasis(tangents[0])
	for i := 1; i < ringCount; i++ {
		// Project previous u onto plane perpendicular to tangents[i].
		dot := mcrptDot(us[i-1], tangents[i])
		proj := mcrptSubVec(us[i-1], mcrptScaleVec(tangents[i], dot))
		if mcrptVecLen(proj) < 1e-5 {
			us[i], vs[i] = mcrptOrthoBasis(tangents[i])
		} else {
			us[i] = mcrptNormalize(proj)
			vs[i] = mcrptNormalize(mcrptCross(tangents[i], us[i]))
		}
	}

	base := uint32(len(sm.positions))
	vCoord := 0.0
	for i := 0; i < ringCount; i++ {
		p := pts[i%n]
		if i > 0 {
			vCoord += mcrptVecLen(mcrptSubVec(p, pts[(i-1)%n]))
		}
		uVec := us[i]
		vVec := vs[i]
		for s := 0; s <= segs; s++ {
			frac := float64(s) / float64(segs)
			ang := frac * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			norm := mcrptNormalize(mcrptAddVec(mcrptScaleVec(uVec, ca), mcrptScaleVec(vVec, sa)))
			pos := mcrptAddVec(p, mcrptScaleVec(norm, radius))
			sm.positions = append(sm.positions, pos)
			sm.normals = append(sm.normals, norm)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(frac), Y: float32(vCoord * 4.0)})
		}
	}

	stride := uint32(segs + 1)
	for i := 0; i < ringCount-1; i++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(i)*stride + uint32(s)
			b := a + 1
			c := a + stride
			d := c + 1
			sm.indices = append(sm.indices, a, b, c, b, d, c)
		}
	}
}

func mcrptAddLatheAxis(sm *mcrptSubmesh, origin, axis math3d.Vec3, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	dir := mcrptNormalize(axis)
	u, v := mcrptOrthoBasis(dir)

	// Precompute outward 2D profile normals (dr, dy) -> outward radial/axial normal.
	pNormR := make([]float64, len(profile))
	pNormY := make([]float64, len(profile))
	for i := range profile {
		var dr, dy float64
		if i == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if i == len(profile)-1 {
			dr = profile[i][0] - profile[i-1][0]
			dy = profile[i][1] - profile[i-1][1]
		} else {
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Outward normal for ascending-y profile is (dy, -dr); flip if profile descends in y.
		nr, ny := dy, -dr
		if profile[len(profile)-1][1] < profile[0][1] {
			nr, ny = -dy, dr
		}
		nLen := math.Hypot(nr, ny)
		if nLen < 1e-6 {
			nr, ny = 1, 0
		} else {
			nr /= nLen
			ny /= nLen
		}
		pNormR[i] = nr
		pNormY[i] = ny
	}

	base := uint32(len(sm.positions))
	for i, pt := range profile {
		rad := pt[0]
		yVal := pt[1]
		vCoord := float64(i) / float64(len(profile)-1)
		for s := 0; s <= segs; s++ {
			frac := float64(s) / float64(segs)
			ang := frac * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mcrptAddVec(mcrptScaleVec(u, ca), mcrptScaleVec(v, sa))
			pos := mcrptAddVec(origin, mcrptAddVec(mcrptScaleVec(dir, yVal), mcrptScaleVec(radial, rad)))
			norm := mcrptNormalize(mcrptAddVec(mcrptScaleVec(radial, pNormR[i]), mcrptScaleVec(dir, pNormY[i])))
			sm.positions = append(sm.positions, pos)
			sm.normals = append(sm.normals, norm)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(frac), Y: float32(vCoord)})
		}
	}

	stride := uint32(segs + 1)
	descending := profile[len(profile)-1][1] < profile[0][1]
	for i := 0; i < len(profile)-1; i++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(i)*stride + uint32(s)
			b := a + 1
			c := a + stride
			d := c + 1
			if descending {
				sm.indices = append(sm.indices, a, c, b, b, c, d)
			} else {
				sm.indices = append(sm.indices, a, b, c, b, d, c)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Vector Math Helpers
// ---------------------------------------------------------------------------

func mcrptAddVec(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mcrptSubVec(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mcrptScaleVec(v math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: v.X * f, Y: v.Y * f, Z: v.Z * f}
}

func mcrptLerpVec(a, b math3d.Vec3, t float64) math3d.Vec3 {
	f := float32(t)
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*f,
		Y: a.Y + (b.Y-a.Y)*f,
		Z: a.Z + (b.Z-a.Z)*f,
	}
}

func mcrptDot(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

func mcrptCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mcrptVecLen(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mcrptNormalize(v math3d.Vec3) math3d.Vec3 {
	l := mcrptVecLen(v)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mcrptOrthoBasis(axis math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(mcrptDot(axis, ref)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mcrptNormalize(mcrptCross(ref, axis))
	v := mcrptNormalize(mcrptCross(axis, u))
	return u, v
}
