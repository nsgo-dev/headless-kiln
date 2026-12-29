package meshst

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
	msthDefaultStyle  = "classic"
	msthDefaultWidth  = 24.0
	msthDefaultDepth  = 24.0
	msthDefaultHeight = 5.5
	msthDefaultRuined = 0.35
	msthDefaultSeed   = int64(1)
)

var MeshstonehengeCommand = &clikit.Command{
	Name:    "meshstonehenge",
	Summary: "Generate procedural Neolithic stone circle henge, Highland standing-stone ring, and arcane ley-line solstice circle GLBs",
	Define:  msthDefine,
}

type msthOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Ruined float64
	Seed   int64
}

type msthReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Ruined    float64    `json:"ruined"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msthResult struct {
	clikit.Result
	msthReport
}

func msthDefaultOptions() msthOptions {
	return msthOptions{
		Style:  msthDefaultStyle,
		Width:  msthDefaultWidth,
		Depth:  msthDefaultDepth,
		Height: msthDefaultHeight,
		Ruined: msthDefaultRuined,
		Seed:   msthDefaultSeed,
	}
}

func msthDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := msthDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		ruined  float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.StringVar(&style, "style", defaults.Style, "stone circle `style`: classic, highland, or arcane")
	fs.Float64Var(&width, "width", defaults.Width, "overall henge diameter along X in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall henge diameter along Z in `metres` (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "tallest monolith or trilithon height in `metres` (> 0)")
	fs.Float64Var(&ruined, "ruined", defaults.Ruined, "weathering and toppled stone `ratio` in [0, 1]")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for stone irregularity, lichen, and fallen slabs")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh stonehenge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh stonehenge needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !msthValidStyle(style) {
			return clikit.Usagef("-style must be classic, highland, or arcane, got %q", style)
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
		if math.IsNaN(ruined) || math.IsInf(ruined, 0) || ruined < 0 || ruined > 1 {
			return clikit.Usagef("-ruined must be finite and in [0, 1], got %v", ruined)
		}

		opts := msthOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Ruined: ruined,
			Seed:   seed,
		}

		rep, err := msthWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msthResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshstonehenge"},
			msthReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, ruined=%.2f, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Ruined, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msthValidStyle(s string) bool {
	switch s {
	case "classic", "highland", "arcane":
		return true
	default:
		return false
	}
}

type msthBuilders struct {
	sarsen      *msthSubmesh
	slate       *msthSubmesh
	turf        *msthSubmesh
	lichen      *msthSubmesh
	runeCyan    *msthSubmesh
	runeEmerald *msthSubmesh
}

func msthBuild(opts msthOptions) (*scenemodel.Built, msthReport, error) {
	if !msthValidStyle(opts.Style) {
		return nil, msthReport{}, fmt.Errorf("gen mesh stonehenge: invalid style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width <= 0 {
		return nil, msthReport{}, fmt.Errorf("gen mesh stonehenge: invalid width %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth <= 0 {
		return nil, msthReport{}, fmt.Errorf("gen mesh stonehenge: invalid depth %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height <= 0 {
		return nil, msthReport{}, fmt.Errorf("gen mesh stonehenge: invalid height %v", opts.Height)
	}
	if math.IsNaN(opts.Ruined) || math.IsInf(opts.Ruined, 0) || opts.Ruined < 0 || opts.Ruined > 1 {
		return nil, msthReport{}, fmt.Errorf("gen mesh stonehenge: invalid ruined %v", opts.Ruined)
	}

	b := &msthBuilders{
		sarsen:      &msthSubmesh{},
		slate:       &msthSubmesh{},
		turf:        &msthSubmesh{},
		lichen:      &msthSubmesh{},
		runeCyan:    &msthSubmesh{},
		runeEmerald: &msthSubmesh{},
	}
	rng := msthNewRNG(opts.Seed)

	switch opts.Style {
	case "classic":
		msthBuildClassic(b, opts, rng)
	case "highland":
		msthBuildHighland(b, opts, rng)
	case "arcane":
		msthBuildArcane(b, opts, rng)
	}

	allSubs := []*msthSubmesh{b.sarsen, b.slate, b.turf, b.lichen, b.runeCyan, b.runeEmerald}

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

	sarsenRGB := msthSRGB3(0.56, 0.54, 0.50)
	slateRGB := msthSRGB3(0.24, 0.27, 0.31)
	turfRGB := msthSRGB3(0.23, 0.34, 0.19)
	lichenRGB := msthSRGB3(0.54, 0.59, 0.41)
	cyanRGB := msthSRGB3(0.18, 0.88, 1.00)
	emeraldRGB := msthSRGB3(0.16, 0.94, 0.54)

	if opts.Style == "highland" {
		sarsenRGB = msthSRGB3(0.46, 0.47, 0.45)
		turfRGB = msthSRGB3(0.19, 0.30, 0.16)
		lichenRGB = msthSRGB3(0.48, 0.56, 0.34)
	} else if opts.Style == "arcane" {
		sarsenRGB = msthSRGB3(0.36, 0.39, 0.44)
		slateRGB = msthSRGB3(0.16, 0.19, 0.24)
		turfRGB = msthSRGB3(0.16, 0.25, 0.18)
	}

	sarsenMat := scenemodel.Material{
		Name:      "stonehenge_sarsen",
		BaseColor: math3d.Vec4{X: float32(sarsenRGB[0]), Y: float32(sarsenRGB[1]), Z: float32(sarsenRGB[2]), W: 1},
		Roughness: 0.88,
		Metallic:  0.02,
	}
	slateMat := scenemodel.Material{
		Name:      "stonehenge_slate",
		BaseColor: math3d.Vec4{X: float32(slateRGB[0]), Y: float32(slateRGB[1]), Z: float32(slateRGB[2]), W: 1},
		Roughness: 0.74,
		Metallic:  0.05,
	}
	turfMat := scenemodel.Material{
		Name:      "stonehenge_turf",
		BaseColor: math3d.Vec4{X: float32(turfRGB[0]), Y: float32(turfRGB[1]), Z: float32(turfRGB[2]), W: 1},
		Roughness: 0.95,
		Metallic:  0.0,
	}
	lichenMat := scenemodel.Material{
		Name:      "stonehenge_lichen",
		BaseColor: math3d.Vec4{X: float32(lichenRGB[0]), Y: float32(lichenRGB[1]), Z: float32(lichenRGB[2]), W: 1},
		Roughness: 0.92,
		Metallic:  0.0,
	}
	runeCyanMat := scenemodel.Material{
		Name:      "stonehenge_rune_cyan",
		BaseColor: math3d.Vec4{X: float32(cyanRGB[0]), Y: float32(cyanRGB[1]), Z: float32(cyanRGB[2]), W: 1},
		Emissive: math3d.Vec3{
			X: float32(cyanRGB[0]) * 2.5,
			Y: float32(cyanRGB[1]) * 2.5,
			Z: float32(cyanRGB[2]) * 2.5,
		},
		Roughness: 0.18,
		Metallic:  0.10,
	}
	runeEmeraldMat := scenemodel.Material{
		Name:      "stonehenge_rune_emerald",
		BaseColor: math3d.Vec4{X: float32(emeraldRGB[0]), Y: float32(emeraldRGB[1]), Z: float32(emeraldRGB[2]), W: 1},
		Emissive: math3d.Vec3{
			X: float32(emeraldRGB[0]) * 2.3,
			Y: float32(emeraldRGB[1]) * 2.3,
			Z: float32(emeraldRGB[2]) * 2.3,
		},
		Roughness: 0.16,
		Metallic:  0.12,
	}

	type msthSlot struct {
		sub *msthSubmesh
		mat scenemodel.Material
	}
	slots := []msthSlot{
		{b.sarsen, sarsenMat},
		{b.slate, slateMat},
		{b.turf, turfMat},
		{b.lichen, lichenMat},
		{b.runeCyan, runeCyanMat},
		{b.runeEmerald, runeEmeraldMat},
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
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("stonehenge")
	if err := root.AddChild(node); err != nil {
		return nil, msthReport{}, fmt.Errorf("gen mesh stonehenge: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"stonehenge": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "stonehenge",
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

	rep := msthReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Ruined:    opts.Ruined,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msthCleanVec3(bMin),
		BoundsMax: msthCleanVec3(bMax),
	}
	return built, rep, nil
}

func msthWriteGLB(outPath string, opts msthOptions) (msthReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msthReport{}, errors.New("gen mesh stonehenge: output path is required")
	}

	built, rep, err := msthBuild(opts)
	if err != nil {
		return msthReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msthReport{}, fmt.Errorf("gen mesh stonehenge: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msthReport{}, fmt.Errorf("gen mesh stonehenge: mkdir: %w", err)
	}
	if err := msthWriteFileAtomic(outPath, glbBytes); err != nil {
		return msthReport{}, fmt.Errorf("gen mesh stonehenge: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style builders
// -----------------------------------------------------------------------------

// msthBuildClassic constructs a Stonehenge-inspired Neolithic monument:
// mossy earthen henge berm, outer sarsen circle bridged by curved lintels,
// inner horseshoe of taller trilithons, bluestone ring, and central slate altar.
func msthBuildClassic(b *msthBuilders, opts msthOptions, rng *msthRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	avgR := (rx + rz) * 0.5
	maxH := opts.Height
	ruin := opts.Ruined

	// Low mossy turf floor pad inside the henge.
	turfH := math.Min(0.32, maxH*0.06)
	msthAddEllipticMound(b.turf, rx*0.92, rz*0.92, turfH, 40, rng)

	// Outer earthen henge berm with solstice entrance causeway at +Z (ang = pi/2).
	bermH := math.Min(0.75, maxH*0.14)
	msthAddEarthenBerm(b.turf, rx, rz, 0.80, 1.00, bermH, math.Pi*0.5, 0.24, 48, rng)

	// Outer sarsen circle: 16 upright monoliths bridged by curved stone lintels.
	const outerCount = 16
	outerRx := rx * 0.68
	outerRz := rz * 0.68
	outerUprightH := maxH * 0.64
	lintelThickY := maxH * 0.12
	stoneW := math.Max(0.45, math.Min(avgR*0.11, outerUprightH*0.36))
	stoneD := stoneW * 0.62

	standing := make([]bool, outerCount)
	topY := make([]float64, outerCount)
	angles := make([]float64, outerCount)

	for i := 0; i < outerCount; i++ {
		ang := float64(i)/float64(outerCount)*2*math.Pi + math.Pi/float64(outerCount)
		angles[i] = ang
		cx := math.Cos(ang) * outerRx
		cz := math.Sin(ang) * outerRz
		// Face inward toward the circle center.
		yaw := math.Atan2(-cx, -cz)

		roll := rng.float64()
		// Preserve entrance portal stones near +Z unless ruined is extreme.
		distToEntrance := math.Abs(msthWrapAngle(ang - math.Pi*0.5))
		fallThreshold := ruin * 0.52
		if distToEntrance < 0.45 {
			fallThreshold *= 0.45
		}

		if roll < fallThreshold {
			standing[i] = false
			// Leave a fractured stump and a toppled monolith slab nearby.
			stumpH := outerUprightH * (0.18 + rng.float64()*0.22)
			msthAddWeatheredMonolith(b.sarsen, b.lichen, [3]float64{cx, turfH * 0.75, cz},
				stoneW, stoneD, stumpH, 0.92, (rng.float64()-0.5)*0.08, yaw, (rng.float64()-0.5)*0.08, 4, 0.04, true, rng)
			fallDir := ang + (rng.float64()-0.5)*0.55
			fx := cx + math.Cos(fallDir)*(outerUprightH*0.42)
			fz := cz + math.Sin(fallDir)*(outerUprightH*0.42)
			msthAddFallenSlab(b.sarsen, b.lichen, fx, turfH*0.85+stoneD*0.42, fz,
				outerUprightH*0.72, stoneW*0.95, stoneD*0.92, fallDir+math.Pi*0.5, (rng.float64()-0.5)*0.08, (rng.float64()-0.5)*0.12, rng)
			continue
		}

		standing[i] = true
		hVar := outerUprightH * (0.96 + rng.float64()*0.06)
		leanX := (rng.float64() - 0.5) * (0.04 + ruin*0.09)
		leanZ := (rng.float64() - 0.5) * (0.04 + ruin*0.09)
		baseY := turfH * 0.80
		msthAddWeatheredMonolith(b.sarsen, b.lichen, [3]float64{cx, baseY, cz},
			stoneW, stoneD, hVar, 0.86, leanX, yaw, leanZ, 6, 0.035, false, rng)
		topY[i] = baseY + hVar

		// Mortise-and-tenon nub on top of upright.
		msthAddTaperedCylinder(b.sarsen, cx, topY[i], cz, stoneD*0.16, stoneD*0.11, lintelThickY*0.24, 6, rng)
	}

	// Curved stone lintels bridging consecutive standing outer uprights.
	for i := 0; i < outerCount; i++ {
		next := (i + 1) % outerCount
		// Keep a dramatic entrance gap at the solstice axis (+Z) only if not bridged;
		// real Stonehenge has a full lintel ring, with ruined breaks.
		lintelDropChance := ruin * 0.72
		if !standing[i] || !standing[next] || rng.float64() < lintelDropChance {
			// Scatter a broken lintel fragment on the turf when ruined > 0.
			if ruin > 0.05 && rng.float64() < 0.65 {
				midAng := msthMidAngle(angles[i], angles[next])
				radOff := 0.86 + rng.float64()*0.28
				fx := math.Cos(midAng) * outerRx * radOff
				fz := math.Sin(midAng) * outerRz * radOff
				spanLen := (2 * math.Pi * avgR * 0.68) / float64(outerCount) * (0.55 + rng.float64()*0.30)
				msthAddFallenSlab(b.sarsen, b.lichen, fx, turfH*0.82+lintelThickY*0.42, fz,
					spanLen, stoneD*1.05, lintelThickY*0.92, midAng+(rng.float64()-0.5)*0.6, (rng.float64()-0.5)*0.10, (rng.float64()-0.5)*0.10, rng)
			}
			continue
		}

		yLintel := math.Min(topY[i], topY[next]) - lintelThickY*0.06
		msthAddCurvedLintel(b.sarsen, b.lichen, outerRx, outerRz, angles[i], angles[next],
			yLintel, lintelThickY, stoneD*1.08, 4, 0.03, rng)
	}

	// Inner horseshoe of 5 taller trilithons opening toward the solstice entrance (+Z).
	// Center grand trilithon sits at -Z (ang = -pi/2), flanked symmetrically by 2 pairs.
	triAngles := []float64{
		-math.Pi * 0.5,
		-math.Pi*0.5 - 0.56,
		-math.Pi*0.5 + 0.56,
		-math.Pi*0.5 - 1.12,
		-math.Pi*0.5 + 1.12,
	}
	triHeightScales := []float64{0.88, 0.78, 0.78, 0.68, 0.68}
	triRx := rx * 0.42
	triRz := rz * 0.42
	triLintelH := maxH * 0.13

	for idx, ang := range triAngles {
		uprightH := maxH * triHeightScales[idx]
		// Ensure grand central trilithon reaches opts.Height cleanly when intact.
		if idx == 0 {
			uprightH = maxH - turfH*0.85 - triLintelH
			if uprightH < maxH*0.65 {
				uprightH = maxH * 0.65
			}
		}
		triW := stoneW * 1.15
		triD := stoneD * 1.18
		pairHalfSpan := 0.16

		angL := ang - pairHalfSpan
		angR := ang + pairHalfSpan
		cxL, czL := math.Cos(angL)*triRx, math.Sin(angL)*triRz
		cxR, czR := math.Cos(angR)*triRx, math.Sin(angR)*triRz
		yaw := math.Atan2(-math.Cos(ang)*triRx, -math.Sin(ang)*triRz)
		baseY := turfH * 0.85

		// At high ruin, one of the outer trilithons may lose its lintel or topple one upright.
		lintelFallen := idx > 0 && rng.float64() < ruin*0.55
		rightToppled := idx > 2 && rng.float64() < ruin*0.45

		msthAddWeatheredMonolith(b.sarsen, b.lichen, [3]float64{cxL, baseY, czL},
			triW, triD, uprightH, 0.88, (rng.float64()-0.5)*0.03, yaw, (rng.float64()-0.5)*0.03, 6, 0.035, false, rng)

		if rightToppled {
			msthAddWeatheredMonolith(b.sarsen, b.lichen, [3]float64{cxR, baseY, czR},
				triW, triD, uprightH*0.26, 0.94, 0.05, yaw, -0.04, 4, 0.04, true, rng)
			msthAddFallenSlab(b.sarsen, b.lichen, cxR*0.78, baseY+triD*0.45, czR*0.78,
				uprightH*0.74, triW, triD, yaw+0.4, 0.04, 0.06, rng)
		} else {
			msthAddWeatheredMonolith(b.sarsen, b.lichen, [3]float64{cxR, baseY, czR},
				triW, triD, uprightH, 0.88, (rng.float64()-0.5)*0.03, yaw, (rng.float64()-0.5)*0.03, 6, 0.035, false, rng)
		}

		if !lintelFallen && !rightToppled {
			spanDist := math.Hypot(cxR-cxL, czR-czL) + triW*1.22
			midX, midZ := (cxL+cxR)*0.5, (czL+czR)*0.5
			msthAddLintelBlock(b.sarsen, b.lichen, midX, baseY+uprightH-triLintelH*0.05, midZ,
				spanDist, triLintelH, triD*1.12, yaw, 0.03, rng)
		} else if ruin > 0.1 {
			midX, midZ := (cxL+cxR)*0.42, (czL+czR)*0.42
			spanDist := math.Hypot(cxR-cxL, czR-czL) * 0.95
			msthAddFallenSlab(b.sarsen, b.lichen, midX, baseY+triLintelH*0.46, midZ,
				spanDist, triD*1.05, triLintelH*0.92, yaw+0.25, 0.05, -0.04, rng)
		}
	}

	// Inner bluestone ring (dark slate smaller standing stones).
	const blueCount = 12
	blueRx := rx * 0.54
	blueRz := rz * 0.54
	blueH := maxH * 0.30
	blueW := stoneW * 0.56
	for i := 0; i < blueCount; i++ {
		ang := float64(i)/float64(blueCount)*2*math.Pi + 0.18
		if math.Abs(msthWrapAngle(ang-math.Pi*0.5)) < 0.30 {
			continue // leave solstice entrance clear
		}
		if rng.float64() < ruin*0.35 {
			continue
		}
		bx := math.Cos(ang) * blueRx
		bz := math.Sin(ang) * blueRz
		yaw := math.Atan2(-bx, -bz)
		msthAddTaperedMenhir(b.slate, b.lichen, bx, turfH*0.85, bz,
			blueW, blueW*0.72, blueH*(0.82+rng.float64()*0.34),
			(rng.float64()-0.5)*0.12, (rng.float64()-0.5)*0.12,
			(rng.float64()-0.5)*0.08, yaw, (rng.float64()-0.5)*0.08, rng)
	}

	// Flat recumbent central Altar Stone (dark slate) slightly embedded in turf.
	altarW := math.Max(1.4, avgR*0.26)
	altarD := altarW * 0.52
	altarH := math.Max(0.28, maxH*0.07)
	msthAddLintelBlock(b.slate, b.lichen, 0, turfH*0.72, -rz*0.08, altarW, altarH, altarD, 0.06, 0.02, rng)

	// Portal / Heel Stone pair framing the solstice entrance avenue at +Z.
	portalH := maxH * 0.52
	for _, side := range []float64{-1, 1} {
		px := side * rx * 0.20
		pz := rz * 0.90
		msthAddWeatheredMonolith(b.sarsen, b.lichen, [3]float64{px, turfH * 0.45, pz},
			stoneW*0.95, stoneD*0.90, portalH*(0.92+rng.float64()*0.14), 0.78,
			(rng.float64()-0.5)*0.08, side*0.18, (rng.float64()-0.5)*0.08, 5, 0.04, false, rng)
	}
}

// msthBuildHighland constructs a Celtic/Scottish Highland standing-stone ring:
// rugged mossy knoll, jagged tapered menhirs, central mossy cairn hearth,
// spiral-carved threshold stone, and glacial erratic boulders.
func msthBuildHighland(b *msthBuilders, opts msthOptions, rng *msthRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	avgR := (rx + rz) * 0.5
	maxH := opts.Height
	ruin := opts.Ruined

	// Rugged mossy highland knoll with terraced stone kerb.
	knollH := math.Min(0.65, maxH*0.12)
	msthAddEllipticMound(b.turf, rx, rz, knollH, 44, rng)

	// Kerb ring of rough slate stones anchoring the knoll perimeter.
	const kerbCount = 24
	for i := 0; i < kerbCount; i++ {
		ang := float64(i) / float64(kerbCount) * 2 * math.Pi
		if math.Abs(msthWrapAngle(ang-math.Pi*0.5)) < 0.28 {
			continue // threshold entrance gap
		}
		kx := math.Cos(ang) * rx * 0.90
		kz := math.Sin(ang) * rz * 0.90
		msthAddBoulder(b.slate, kx, knollH*0.38, kz,
			avgR*0.055*(0.8+rng.float64()*0.4), knollH*0.42, avgR*0.045*(0.8+rng.float64()*0.4), ang, rng)
	}

	// Ring of 12 jagged tapered standing menhirs.
	const menhirCount = 12
	ringRx := rx * 0.70
	ringRz := rz * 0.70
	baseW := math.Max(0.45, math.Min(avgR*0.11, maxH*0.26))
	baseD := baseW * 0.64

	for i := 0; i < menhirCount; i++ {
		ang := float64(i)/float64(menhirCount)*2*math.Pi + math.Pi/float64(menhirCount)
		mx := math.Cos(ang) * ringRx
		mz := math.Sin(ang) * ringRz
		yaw := math.Atan2(-mx, -mz) + (rng.float64()-0.5)*0.32

		// Tallest guardian menhir opposite the entrance (-Z) hits target maxH.
		hFrac := 0.64 + 0.24*math.Max(0, -math.Sin(ang)) + rng.float64()*0.12
		if hFrac > 1.0 {
			hFrac = 1.0
		}
		menhirH := (maxH - knollH*0.85) * hFrac
		if menhirH < maxH*0.45 {
			menhirH = maxH * 0.45
		}

		// Keep the tallest northern stone standing as the landmark silhouette.
		canFall := math.Sin(ang) > -0.85
		if canFall && rng.float64() < ruin*0.55 {
			// Fractured stump + fallen jagged menhir.
			msthAddTaperedMenhir(b.sarsen, b.lichen, mx, knollH*0.78, mz,
				baseW, baseD, menhirH*0.24, 0.15, -0.1,
				(rng.float64()-0.5)*0.12, yaw, (rng.float64()-0.5)*0.12, rng)
			fx := mx + math.Cos(ang)*menhirH*0.34
			fz := mz + math.Sin(ang)*menhirH*0.34
			msthAddFallenSlab(b.sarsen, b.lichen, fx, knollH*0.78+baseD*0.42, fz,
				menhirH*0.70, baseW*0.9, baseD*0.85, ang+0.35, 0.08, -0.07, rng)
			continue
		}

		slantX := (rng.float64() - 0.5) * 0.34
		slantZ := (rng.float64() - 0.5) * 0.34
		leanX := (rng.float64() - 0.5) * (0.06 + ruin*0.14)
		leanZ := (rng.float64() - 0.5) * (0.06 + ruin*0.14)
		msthAddTaperedMenhir(b.sarsen, b.lichen, mx, knollH*0.78, mz,
			baseW*(0.85+rng.float64()*0.30), baseD*(0.85+rng.float64()*0.30),
			menhirH, slantX, slantZ, leanX, yaw, leanZ, rng)

		// Packing boulders wedged at the base of each menhir.
		for k := 0; k < 2; k++ {
			ba := ang + (float64(k)*2-1)*0.45 + (rng.float64()-0.5)*0.3
			bx := mx + math.Cos(ba)*baseW*0.62
			bz := mz + math.Sin(ba)*baseW*0.62
			msthAddBoulder(b.slate, bx, knollH*0.84, bz, baseW*0.28, baseW*0.20, baseW*0.24, ba, rng)
		}
	}

	// Central mossy cairn hearth: low turf mound + stacked ring of dark slate hearth stones.
	cairnR := math.Max(1.3, avgR*0.22)
	cairnH := math.Max(0.45, maxH*0.12)
	msthAddEllipticMound(b.turf, cairnR*1.15, cairnR*1.15, knollH+cairnH*0.55, 24, rng)
	// Sunken dark hearth slab in the center.
	msthAddTaperedCylinder(b.slate, 0, knollH+cairnH*0.32, 0, cairnR*0.58, cairnR*0.54, cairnH*0.22, 12, rng)
	// Two stacked tiers of cairn hearth stones around the fire pit.
	const cairnStones = 10
	for tier := 0; tier < 2; tier++ {
		tierR := cairnR * (0.76 - float64(tier)*0.12)
		tierY := knollH + cairnH*(0.38+float64(tier)*0.32)
		for i := 0; i < cairnStones; i++ {
			ang := float64(i)/float64(cairnStones)*2*math.Pi + float64(tier)*0.31
			sx := math.Cos(ang) * tierR
			sz := math.Sin(ang) * tierR
			msthAddBoulder(b.slate, sx, tierY, sz,
				cairnR*0.22*(0.85+rng.float64()*0.3), cairnH*0.24, cairnR*0.18*(0.85+rng.float64()*0.3), ang, rng)
		}
	}
	// Lichen cap stones on the cairn rim.
	for i := 0; i < 5; i++ {
		ang := float64(i)/5.0*2*math.Pi + 0.4
		msthAddBoulder(b.lichen, math.Cos(ang)*cairnR*0.68, knollH+cairnH*0.88, math.Sin(ang)*cairnR*0.68,
			cairnR*0.14, cairnH*0.09, cairnR*0.12, ang, rng)
	}

	// Spiral-carved threshold stone at the southern entrance (+Z).
	threshW := math.Max(1.6, avgR*0.24)
	threshD := threshW * 0.46
	threshH := math.Max(0.32, maxH*0.08)
	threshZ := rz * 0.78
	msthAddLintelBlock(b.sarsen, b.lichen, 0, knollH*0.72, threshZ, threshW, threshH, threshD, 0, 0.025, rng)

	// Raised triple-spiral Celtic relief rings carved into the threshold slab face & top.
	for _, offsetX := range []float64{-threshW * 0.28, 0, threshW * 0.28} {
		msthAddSpiralRelief(b.slate, offsetX, knollH*0.72+threshH+0.01, threshZ, threshD*0.30, 0.035, 14)
	}
	// Flanking short portal guardian stones.
	for _, side := range []float64{-1, 1} {
		msthAddTaperedMenhir(b.slate, b.lichen, side*threshW*0.72, knollH*0.70, threshZ+threshD*0.35,
			baseW*0.75, baseD*0.75, maxH*0.42, -side*0.16, 0.08, 0, side*0.25, 0, rng)
	}
}

// msthBuildArcane constructs an RPG fantasy awakened solstice stone circle:
// terraced stone dais & mossy berm, inlaid glowing ley-line channels, 12 rune-carved
// monoliths, levitating broken lintel fragments, and a central ley-line crystal focus.
func msthBuildArcane(b *msthBuilders, opts msthOptions, rng *msthRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	avgR := (rx + rz) * 0.5
	maxH := opts.Height
	ruin := opts.Ruined

	// Outer mossy earthen henge berm & inner terraced dark-slate ritual dais.
	bermH := math.Min(0.60, maxH*0.11)
	msthAddEarthenBerm(b.turf, rx, rz, 0.82, 1.00, bermH, math.Pi*0.5, 0.28, 48, rng)
	msthAddEllipticMound(b.turf, rx*0.86, rz*0.86, bermH*0.45, 36, rng)

	daisY := bermH * 0.42
	daisH := math.Min(0.32, maxH*0.06)
	msthAddTaperedCylinder(b.slate, 0, daisY, 0, rx*0.76, rx*0.74, daisH*0.55, 24, rng)
	msthAddTaperedCylinder(b.slate, 0, daisY+daisH*0.55, 0, rx*0.30, rx*0.27, daisH*0.65, 16, rng)

	floorY := daisY + daisH*0.55
	altarTopY := daisY + daisH*1.20

	// Concentric glowing cyan & emerald solstice ley-line rings inlaid in the dais.
	msthAddDiscRing(b.runeCyan, 0, floorY, 0, rx*0.60, rx*0.625, 0, 0.04, 36)
	msthAddDiscRing(b.runeEmerald, 0, floorY, 0, rx*0.36, rx*0.38, 0, 0.04, 28)

	// Ring of 12 arcane monoliths with glowing runes and levitating broken lintel shards.
	const monoCount = 12
	ringRx := rx * 0.66
	ringRz := rz * 0.66
	monoH := maxH * 0.68
	monoW := math.Max(0.45, math.Min(avgR*0.10, monoH*0.32))
	monoD := monoW * 0.65

	angles := make([]float64, monoCount)
	topY := make([]float64, monoCount)

	for i := 0; i < monoCount; i++ {
		ang := float64(i)/float64(monoCount)*2*math.Pi + math.Pi/float64(monoCount)
		angles[i] = ang
		mx := math.Cos(ang) * ringRx
		mz := math.Sin(ang) * ringRz
		yaw := math.Atan2(-mx, -mz)

		// Radial glowing ley-line channel from center dais out to each monolith.
		channelLen := math.Hypot(mx, mz) - rx*0.28
		if channelLen > 0.2 {
			midR := rx*0.28 + channelLen*0.5
			chSub := b.runeCyan
			if i%2 == 1 {
				chSub = b.runeEmerald
			}
			msthAddBox(chSub, math.Cos(ang)*midR, floorY+0.02, math.Sin(ang)*midR,
				0.10, 0.04, channelLen, 0, yaw, 0)
		}

		// Slight arcane fracture / tilt controlled by ruined.
		tilted := rng.float64() < ruin*0.45
		hFactor := 0.92 + rng.float64()*0.14
		if tilted {
			hFactor *= 0.80
		}
		curH := monoH * hFactor
		leanX := (rng.float64() - 0.5) * (0.03 + ruin*0.12)
		leanZ := (rng.float64() - 0.5) * (0.03 + ruin*0.12)

		// Dark slate plinth beneath each monolith.
		msthAddBox(b.slate, mx, floorY+0.12, mz, monoW*1.32, 0.24, monoD*1.32, 0, yaw, 0)

		msthAddWeatheredMonolith(b.sarsen, b.lichen, [3]float64{mx, floorY + 0.22, mz},
			monoW, monoD, curH, 0.78, leanX, yaw, leanZ, 6, 0.025, tilted, rng)
		topY[i] = floorY + 0.22 + curH

		// Carved glowing rune glyphs on the inward-facing & outward-facing monolith faces.
		runeSub := b.runeCyan
		if i%2 == 1 {
			runeSub = b.runeEmerald
		}
		inX := -math.Cos(ang)
		inZ := -math.Sin(ang)
		faceOff := monoD * 0.48
		for g := 0; g < 3; g++ {
			gy := floorY + 0.22 + curH*(0.24+float64(g)*0.24)
			msthAddRuneGlyph(runeSub, mx+inX*faceOff, gy, mz+inZ*faceOff, yaw, monoW*0.44, curH*0.18, 0.06, (i+g)%3)
			msthAddRuneGlyph(runeSub, mx-inX*faceOff, gy, mz-inZ*faceOff, yaw+math.Pi, monoW*0.40, curH*0.16, 0.05, (i+g+1)%3)
		}

		// Floating cap shard hovering above each monolith.
		hoverY := topY[i] + maxH*(0.06+rng.float64()*0.07)
		shardH := maxH * (0.08 + rng.float64()*0.06)
		msthAddCrystalSpire(b.slate, mx, hoverY+shardH*0.5, mz, monoW*0.26, shardH, 6,
			(rng.float64()-0.5)*0.22, yaw, (rng.float64()-0.5)*0.22)
		msthAddCrystalSpire(runeSub, mx, hoverY+shardH*0.5, mz, monoW*0.12, shardH*1.12, 6,
			(rng.float64()-0.5)*0.22, yaw, (rng.float64()-0.5)*0.22)
	}

	// Levitating broken lintel fragments hovering between monoliths.
	lintelH := maxH * 0.10
	for i := 0; i < monoCount; i++ {
		next := (i + 1) % monoCount
		midAng := msthMidAngle(angles[i], angles[next])
		// Keep the entrance sightline open at +Z.
		if math.Abs(msthWrapAngle(midAng-math.Pi*0.5)) < 0.35 {
			continue
		}

		hoverBase := math.Max(topY[i], topY[next]) + maxH*(0.05+ruin*0.08)
		// Split each lintel into 1 or 2 levitating fragments depending on ruin.
		frags := 1
		if ruin > 0.2 || i%2 == 0 {
			frags = 2
		}
		for f := 0; f < frags; f++ {
			t := 0.5
			if frags == 2 {
				t = 0.28 + float64(f)*0.44
			}
			fragAng := msthLerpAngle(angles[i], angles[next], t)
			fx := math.Cos(fragAng) * ringRx
			fz := math.Sin(fragAng) * ringRz
			fy := hoverBase + (rng.float64()-0.3)*maxH*0.08
			yaw := math.Atan2(-fx, -fz)
			fragLen := (2 * math.Pi * avgR * 0.66) / float64(monoCount) * (0.34 + (1.0-ruin)*0.22)
			pitch := (rng.float64() - 0.5) * (0.14 + ruin*0.32)
			roll := (rng.float64() - 0.5) * (0.16 + ruin*0.28)
			msthAddFallenSlab(b.sarsen, b.lichen, fx, fy, fz, fragLen, monoD*0.95, lintelH, yaw, pitch, roll, rng)

			// Glowing rune core strip along the underside of the levitating lintel.
			coreSub := b.runeCyan
			if (i+f)%2 == 1 {
				coreSub = b.runeEmerald
			}
			msthAddBox(coreSub, fx, fy-lintelH*0.48, fz, fragLen*0.72, 0.06, monoD*0.28, pitch, yaw, roll)
		}
	}

	// Central glowing ley-line crystal focus towering to opts.Height.
	pedestalH := maxH * 0.14
	pedestalR := math.Max(0.75, avgR*0.12)
	msthAddTaperedCylinder(b.slate, 0, altarTopY, 0, pedestalR, pedestalR*0.78, pedestalH, 8, rng)
	msthAddDiscRing(b.runeCyan, 0, altarTopY+pedestalH, 0, pedestalR*0.58, pedestalR*0.74, 0, 0.05, 16)

	crystalBaseY := altarTopY + pedestalH + maxH*0.08
	crystalH := maxH - crystalBaseY
	if crystalH < maxH*0.35 {
		crystalH = maxH * 0.35
	}
	crystalR := math.Max(0.32, avgR*0.055)
	msthAddCrystalSpire(b.runeCyan, 0, crystalBaseY+crystalH*0.5, 0, crystalR, crystalH, 6, 0, 0.25, 0)

	// Orbiting emerald crystal shards flanking the primary focus.
	const orbitCount = 6
	for i := 0; i < orbitCount; i++ {
		ang := float64(i) / float64(orbitCount) * 2 * math.Pi
		ox := math.Cos(ang) * pedestalR * 1.25
		oz := math.Sin(ang) * pedestalR * 1.25
		oy := crystalBaseY + crystalH*(0.30+0.35*math.Abs(math.Sin(ang*1.5)))
		msthAddCrystalSpire(b.runeEmerald, ox, oy, oz, crystalR*0.36, crystalH*0.34, 6,
			math.Sin(ang)*0.22, ang, -math.Cos(ang)*0.22)
	}
}

// -----------------------------------------------------------------------------
// Geometry primitives
// -----------------------------------------------------------------------------

type msthSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *msthSubmesh) addTriFlat(a, b, c [3]float64, uva, uvb, uvc [2]float64) {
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

func (s *msthSubmesh) addQuadFlat(a, b, c, d [3]float64) {
	uLen := math.Sqrt((d[0]-a[0])*(d[0]-a[0]) + (d[1]-a[1])*(d[1]-a[1]) + (d[2]-a[2])*(d[2]-a[2]))
	vLen := math.Sqrt((b[0]-a[0])*(b[0]-a[0]) + (b[1]-a[1])*(b[1]-a[1]) + (b[2]-a[2])*(b[2]-a[2]))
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

func msthAddBox(sub *msthSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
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
		q := msthRotateEuler(p, rx, ry, rz)
		v[i] = [3]float64{cx + q[0], cy + q[1], cz + q[2]}
	}
	// Outward CCW faces.
	sub.addQuadFlat(v[4], v[5], v[6], v[7]) // +Z
	sub.addQuadFlat(v[1], v[0], v[3], v[2]) // -Z
	sub.addQuadFlat(v[5], v[1], v[2], v[6]) // +X
	sub.addQuadFlat(v[0], v[4], v[7], v[3]) // -X
	sub.addQuadFlat(v[7], v[6], v[2], v[3]) // +Y
	sub.addQuadFlat(v[0], v[1], v[5], v[4]) // -Y
}

// msthAddWeatheredMonolith builds a chamfered 8-sided weathered megalithic upright
// with subtle chiseled irregularity and lichen cap patches.
func msthAddWeatheredMonolith(sub, lichenSub *msthSubmesh, baseCenter [3]float64,
	w, d, h, taperTop, rx, ry, rz float64, segsY int, chiselAmp float64, fracturedTop bool, rng *msthRNG) {
	if segsY < 2 {
		segsY = 2
	}
	// Chamfered rectangle 8-point profile in local XZ.
	hw, hd := w*0.5, d*0.5
	cw, cd := hw*0.76, hd*0.76
	profile := [8][2]float64{
		{hw, cd},
		{cw, hd},
		{-cw, hd},
		{-hw, cd},
		{-hw, -cd},
		{-cw, -hd},
		{cw, -hd},
		{hw, -cd},
	}
	const n = 8
	rings := make([][8][3]float64, segsY+1)
	xf := func(p [3]float64) [3]float64 {
		q := msthRotateEuler(p, rx, ry, rz)
		return [3]float64{baseCenter[0] + q[0], baseCenter[1] + q[1], baseCenter[2] + q[2]}
	}

	for iy := 0; iy <= segsY; iy++ {
		t := float64(iy) / float64(segsY)
		y := t * h
		scale := 1.0 + (taperTop-1.0)*t
		// Slight barrel bulge near mid-lower shaft for authentic sarsen silhouette.
		bulge := 1.0 + 0.04*math.Sin(t*math.Pi)
		for i := 0; i < n; i++ {
			px := profile[i][0] * scale * bulge
			pz := profile[i][1] * scale * bulge
			py := y
			if iy > 0 {
				px += (rng.float64() - 0.5) * w * chiselAmp
				pz += (rng.float64() - 0.5) * d * chiselAmp
			}
			if fracturedTop && iy == segsY {
				py += (rng.float64() - 0.5) * h * 0.22
			}
			rings[iy][i] = xf([3]float64{px, py, pz})
		}
	}

	for iy := 0; iy < segsY; iy++ {
		for i := 0; i < n; i++ {
			next := (i + 1) % n
			sub.addQuadFlat(rings[iy][i], rings[iy+1][i], rings[iy+1][next], rings[iy][next])
		}
	}

	// Bottom and top caps.
	botCenter := xf([3]float64{0, 0, 0})
	topCenterY := h
	if fracturedTop {
		topCenterY = h * 0.96
	}
	topCenter := xf([3]float64{0, topCenterY, 0})
	for i := 0; i < n; i++ {
		next := (i + 1) % n
		sub.addTriFlat(botCenter, rings[0][i], rings[0][next], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		sub.addTriFlat(topCenter, rings[segsY][next], rings[segsY][i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
	}

	// Optional lichen patch hugging upper shoulder.
	if lichenSub != nil && !fracturedTop && rng.float64() < 0.72 {
		patchY := h * (0.68 + rng.float64()*0.18)
		p := xf([3]float64{0, patchY, hd * 0.84})
		msthAddBox(lichenSub, p[0], p[1], p[2], w*0.46, h*0.12, d*0.14, rx, ry, rz)
	}
}

// msthAddCurvedLintel builds a curved megalithic stone lintel spanning [ang0, ang1].
func msthAddCurvedLintel(sub, lichenSub *msthSubmesh, rx, rz, ang0, ang1, yBot, thickY, thickRad float64,
	segs int, chiselAmp float64, rng *msthRNG) {
	if segs < 2 {
		segs = 2
	}
	// Ensure shortest positive arc progression from ang0 to ang1.
	diff := msthWrapAngle(ang1 - ang0)
	if diff < 0 {
		diff += 2 * math.Pi
	}

	halfRad := thickRad * 0.5
	rings := make([][4][3]float64, segs+1)
	for s := 0; s <= segs; s++ {
		t := float64(s) / float64(segs)
		ang := ang0 + diff*t
		ca, sa := math.Cos(ang), math.Sin(ang)
		cx, cz := ca*rx, sa*rz
		// Outward normal of ellipse at ang.
		nx, nz := ca/rx, sa/rz
		nLen := math.Hypot(nx, nz)
		if nLen < 1e-9 {
			nx, nz = ca, sa
		} else {
			nx /= nLen
			nz /= nLen
		}

		jit := func() float64 { return (rng.float64() - 0.5) * thickRad * chiselAmp }
		// 0: inner-bot, 1: outer-bot, 2: outer-top, 3: inner-top
		rings[s][0] = [3]float64{cx - nx*halfRad + jit(), yBot + jit()*0.5, cz - nz*halfRad + jit()}
		rings[s][1] = [3]float64{cx + nx*halfRad + jit(), yBot + jit()*0.5, cz + nz*halfRad + jit()}
		rings[s][2] = [3]float64{cx + nx*halfRad*0.95 + jit(), yBot + thickY + jit()*0.5, cz + nz*halfRad*0.95 + jit()}
		rings[s][3] = [3]float64{cx - nx*halfRad*0.95 + jit(), yBot + thickY + jit()*0.5, cz - nz*halfRad*0.95 + jit()}
	}

	for s := 0; s < segs; s++ {
		r0 := rings[s]
		r1 := rings[s+1]
		// Outer face (+radial)
		sub.addQuadFlat(r0[1], r0[2], r1[2], r1[1])
		// Inner face (-radial)
		sub.addQuadFlat(r1[0], r1[3], r0[3], r0[0])
		// Top face (+Y)
		sub.addQuadFlat(r0[2], r0[3], r1[3], r1[2])
		// Bottom face (-Y)
		sub.addQuadFlat(r1[1], r1[0], r0[0], r0[1])
	}
	// End caps at ang0 and ang1.
	sub.addQuadFlat(rings[0][0], rings[0][3], rings[0][2], rings[0][1])
	sub.addQuadFlat(rings[segs][1], rings[segs][2], rings[segs][3], rings[segs][0])

	// Lichen moss patch on top center of lintel.
	if lichenSub != nil && rng.float64() < 0.65 {
		midAng := ang0 + diff*0.5
		mx := math.Cos(midAng) * rx
		mz := math.Sin(midAng) * rz
		yaw := math.Atan2(-mx, -mz)
		msthAddBox(lichenSub, mx, yBot+thickY+0.03, mz, thickRad*1.3, 0.07, thickRad*0.65, 0, yaw, 0)
	}
}

// msthAddLintelBlock builds a weathered rectangular megalithic lintel or altar slab.
func msthAddLintelBlock(sub, lichenSub *msthSubmesh, cx, yBot, cz, sx, sy, sz, yaw, chiselAmp float64, rng *msthRNG) {
	msthAddWeatheredMonolith(sub, nil, [3]float64{cx, yBot, cz}, sx, sz, sy, 0.96, 0, yaw, 0, 3, chiselAmp, false, rng)
	if lichenSub != nil && rng.float64() < 0.70 {
		msthAddBox(lichenSub, cx, yBot+sy+0.025, cz, sx*0.36, 0.05, sz*0.52, 0, yaw, 0)
	}
}

// msthAddFallenSlab builds a toppled weathered stone monolith or broken lintel on the ground.
func msthAddFallenSlab(sub, lichenSub *msthSubmesh, cx, cy, cz, length, width, thick, yaw, pitch, roll float64, rng *msthRNG) {
	// Orient box horizontally along local X with slight weathered taper via a rotated monolith.
	// Build centered at origin along Y=length, then rotate by pi/2 around Z so length lies along X.
	msthAddBox(sub, cx, cy, cz, length, thick, width, pitch, yaw, roll)
	if lichenSub != nil && rng.float64() < 0.60 {
		msthAddBox(lichenSub, cx, cy+thick*0.52, cz, length*0.42, 0.06, width*0.55, pitch, yaw, roll)
	}
}

// msthAddEllipticMound creates a smooth, low-profile mossy earthen turf pad.
func msthAddEllipticMound(sub *msthSubmesh, rx, rz, h float64, segs int, rng *msthRNG) {
	if segs < 8 {
		segs = 8
	}
	const ringsCount = 3
	rings := make([][][3]float64, ringsCount)
	for ir := 0; ir < ringsCount; ir++ {
		frac := float64(ir+1) / float64(ringsCount)
		// Smooth dome falloff: flat top plateau tapering gently to ground y=0.
		y := h * math.Cos(frac*math.Pi*0.5)
		if ir == ringsCount-1 {
			y = 0
		}
		ring := make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			jitter := 1.0 + (rng.float64()-0.5)*0.02
			ring[i] = [3]float64{math.Cos(ang) * rx * frac * jitter, y, math.Sin(ang) * rz * frac * jitter}
		}
		rings[ir] = ring
	}

	centerTop := [3]float64{0, h, 0}
	centerBot := [3]float64{0, 0, 0}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		sub.addTriFlat(centerTop, rings[0][next], rings[0][i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		for ir := 0; ir < ringsCount-1; ir++ {
			sub.addQuadFlat(rings[ir+1][i], rings[ir][i], rings[ir][next], rings[ir+1][next])
		}
		// Ground bottom cap.
		sub.addTriFlat(centerBot, rings[ringsCount-1][i], rings[ringsCount-1][next], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
	}
}

// msthAddEarthenBerm builds a circular earthen henge bank with a smooth causeway gap at gapAng.
func msthAddEarthenBerm(sub *msthSubmesh, rx, rz, innerScale, outerScale, height, gapAng, gapHalfWidth float64,
	segs int, rng *msthRNG) {
	if segs < 16 {
		segs = 16
	}
	midScale := (innerScale + outerScale) * 0.5
	innerBot := make([][3]float64, segs)
	crest := make([][3]float64, segs)
	outerBot := make([][3]float64, segs)

	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Smoothly flatten berm to ground across the solstice entrance causeway.
		dAng := math.Abs(msthWrapAngle(ang - gapAng))
		hFactor := 1.0
		if dAng < gapHalfWidth {
			hFactor = 0.04
		} else if dAng < gapHalfWidth*1.8 {
			t := (dAng - gapHalfWidth) / (gapHalfWidth * 0.8)
			hFactor = 0.04 + 0.96*(t*t*(3-2*t))
		}
		hCur := height * hFactor * (0.94 + rng.float64()*0.12)

		innerBot[i] = [3]float64{ca * rx * innerScale, 0, sa * rz * innerScale}
		crest[i] = [3]float64{ca * rx * midScale, hCur, sa * rz * midScale}
		outerBot[i] = [3]float64{ca * rx * outerScale, 0, sa * rz * outerScale}
	}

	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		// Outer slope facing outward/upward.
		sub.addQuadFlat(outerBot[i], crest[i], crest[next], outerBot[next])
		// Inner slope facing inward/upward.
		sub.addQuadFlat(crest[i], innerBot[i], innerBot[next], crest[next])
		// Bottom closing strip.
		sub.addQuadFlat(innerBot[i], outerBot[i], outerBot[next], innerBot[next])
	}
}

// msthAddTaperedMenhir builds a jagged, tapered Highland standing stone.
func msthAddTaperedMenhir(sub, lichenSub *msthSubmesh, cx, cy, cz, baseW, baseD, h, slantX, slantZ, rx, ry, rz float64, rng *msthRNG) {
	const sides = 7
	const levels = 5
	xf := func(p [3]float64) [3]float64 {
		q := msthRotateEuler(p, rx, ry, rz)
		return [3]float64{cx + q[0], cy + q[1], cz + q[2]}
	}

	baseAngles := make([]float64, sides)
	radJitter := make([]float64, sides)
	for i := 0; i < sides; i++ {
		baseAngles[i] = float64(i)/float64(sides)*2*math.Pi + (rng.float64()-0.5)*0.18
		radJitter[i] = 0.82 + rng.float64()*0.36
	}

	rings := make([][sides][3]float64, levels)
	for il := 0; il < levels; il++ {
		t := float64(il) / float64(levels)
		y := t * h * 0.90
		// Taper gracefully toward the jagged peak.
		taper := 1.0 - 0.62*t*t
		offX := slantX * baseW * t
		offZ := slantZ * baseD * t
		for i := 0; i < sides; i++ {
			rX := baseW * 0.5 * taper * radJitter[i] * (0.94 + rng.float64()*0.12)
			rZ := baseD * 0.5 * taper * radJitter[i] * (0.94 + rng.float64()*0.12)
			px := offX + math.Cos(baseAngles[i])*rX
			pz := offZ + math.Sin(baseAngles[i])*rZ
			py := y
			if il == levels-1 {
				py += (math.Cos(baseAngles[i])*slantX + math.Sin(baseAngles[i])*slantZ) * h * 0.14
			}
			rings[il][i] = xf([3]float64{px, py, pz})
		}
	}

	for il := 0; il < levels-1; il++ {
		for i := 0; i < sides; i++ {
			next := (i + 1) % sides
			sub.addQuadFlat(rings[il][i], rings[il+1][i], rings[il+1][next], rings[il][next])
		}
	}

	botCenter := xf([3]float64{0, 0, 0})
	apex := xf([3]float64{slantX * baseW * 1.1, h, slantZ * baseD * 1.1})
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		sub.addTriFlat(botCenter, rings[0][i], rings[0][next], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		sub.addTriFlat(apex, rings[levels-1][next], rings[levels-1][i], [2]float64{0.5, 1}, [2]float64{1, 0}, [2]float64{0, 0})
	}

	if lichenSub != nil && rng.float64() < 0.55 {
		p := xf([3]float64{0, h * 0.42, baseD * 0.44})
		msthAddBox(lichenSub, p[0], p[1], p[2], baseW*0.38, h*0.14, baseD*0.14, rx, ry, rz)
	}
}

// msthAddBoulder builds a low-poly faceted glacial boulder.
func msthAddBoulder(sub *msthSubmesh, cx, cy, cz, rx, ry, rz, yaw float64, rng *msthRNG) {
	const sides = 6
	xf := func(p [3]float64) [3]float64 {
		q := msthRotateEuler(p, 0, yaw, 0)
		return [3]float64{cx + q[0], cy + q[1], cz + q[2]}
	}
	bot := xf([3]float64{0, -ry * 0.4, 0})
	top := xf([3]float64{(rng.float64() - 0.5) * rx * 0.25, ry, (rng.float64() - 0.5) * rz * 0.25})
	lowRing := make([][3]float64, sides)
	highRing := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) / float64(sides) * 2 * math.Pi
		j1 := 0.80 + rng.float64()*0.38
		j2 := 0.62 + rng.float64()*0.32
		lowRing[i] = xf([3]float64{math.Cos(ang) * rx * j1, ry * 0.12, math.Sin(ang) * rz * j1})
		highRing[i] = xf([3]float64{math.Cos(ang+0.25) * rx * j2, ry * 0.68, math.Sin(ang+0.25) * rz * j2})
	}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		sub.addQuadFlat(lowRing[i], highRing[i], highRing[next], lowRing[next])
		sub.addTriFlat(top, highRing[next], highRing[i], [2]float64{0.5, 1}, [2]float64{1, 0}, [2]float64{0, 0})
		sub.addTriFlat(bot, lowRing[i], lowRing[next], [2]float64{0.5, 0}, [2]float64{0, 1}, [2]float64{1, 1})
	}
}

// msthAddTaperedCylinder builds a closed tapered cylinder / plinth from yBot to yBot+h.
func msthAddTaperedCylinder(sub *msthSubmesh, cx, yBot, cz, rBot, rTop, h float64, segs int, rng *msthRNG) {
	if segs < 5 {
		segs = 5
	}
	botRing := make([][3]float64, segs)
	topRing := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		j := 1.0
		if rng != nil {
			j = 0.98 + rng.float64()*0.04
		}
		ca, sa := math.Cos(ang)*j, math.Sin(ang)*j
		botRing[i] = [3]float64{cx + ca*rBot, yBot, cz + sa*rBot}
		topRing[i] = [3]float64{cx + ca*rTop, yBot + h, cz + sa*rTop}
	}
	botC := [3]float64{cx, yBot, cz}
	topC := [3]float64{cx, yBot + h, cz}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		sub.addQuadFlat(botRing[i], topRing[i], topRing[next], botRing[next])
		sub.addTriFlat(botC, botRing[i], botRing[next], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		sub.addTriFlat(topC, topRing[next], topRing[i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
	}
}

// msthAddDiscRing builds a flat circular ring (for arcane ley-line rings or carved bands).
func msthAddDiscRing(sub *msthSubmesh, cx, cy, cz, rInner, rOuter, yOff, thick float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	y0 := cy + yOff
	y1 := y0 + thick
	inB := make([][3]float64, segs)
	outB := make([][3]float64, segs)
	inT := make([][3]float64, segs)
	outT := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		inB[i] = [3]float64{cx + ca*rInner, y0, cz + sa*rInner}
		outB[i] = [3]float64{cx + ca*rOuter, y0, cz + sa*rOuter}
		inT[i] = [3]float64{cx + ca*rInner, y1, cz + sa*rInner}
		outT[i] = [3]float64{cx + ca*rOuter, y1, cz + sa*rOuter}
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		sub.addQuadFlat(outB[i], outT[i], outT[next], outB[next])
		sub.addQuadFlat(inB[next], inT[next], inT[i], inB[i])
		sub.addQuadFlat(outT[i], inT[i], inT[next], outT[next])
		sub.addQuadFlat(inB[i], outB[i], outB[next], inB[next])
	}
}

// msthAddSpiralRelief builds a raised Neolithic/Celtic concentric spiral relief on a horizontal slab.
func msthAddSpiralRelief(sub *msthSubmesh, cx, cy, cz, maxR, thick float64, segs int) {
	if segs < 10 {
		segs = 10
	}
	turns := 2.2
	barW := maxR * 0.14
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * turns * 2 * math.Pi
		a1 := t1 * turns * 2 * math.Pi
		r0 := maxR * (0.12 + 0.88*t0)
		r1 := maxR * (0.12 + 0.88*t1)
		x0, z0 := cx+math.Cos(a0)*r0, cz+math.Sin(a0)*r0
		x1, z1 := cx+math.Cos(a1)*r1, cz+math.Sin(a1)*r1
		segLen := math.Hypot(x1-x0, z1-z0)
		if segLen < 1e-4 {
			continue
		}
		yaw := math.Atan2(x1-x0, z1-z0)
		msthAddBox(sub, (x0+x1)*0.5, cy+thick*0.5, (z0+z1)*0.5, barW, thick, segLen*1.08, 0, yaw, 0)
	}
}

// msthAddRuneGlyph builds crisp geometric carved arcane rune bars on a monolith face.
func msthAddRuneGlyph(sub *msthSubmesh, cx, cy, cz, yaw, w, h, d float64, kind int) {
	bar := math.Max(0.03, w*0.16)
	xf := func(lx, ly, lz float64) (float64, float64, float64) {
		q := msthRotateEuler([3]float64{lx, ly, lz}, 0, yaw, 0)
		return cx + q[0], cy + q[1], cz + q[2]
	}

	switch kind % 3 {
	case 0: // Vertical stave + twin upward chevrons.
		msthAddBox(sub, cx, cy, cz, bar, h, d, 0, yaw, 0)
		px, py, pz := xf(w*0.18, h*0.16, 0)
		msthAddBox(sub, px, py, pz, w*0.42, bar, d, 0, yaw, 0.65)
		px, py, pz = xf(-w*0.18, h*0.16, 0)
		msthAddBox(sub, px, py, pz, w*0.42, bar, d, 0, yaw, -0.65)
	case 1: // Diamond solstice sigil + cross bar.
		px, py, pz := xf(0, h*0.22, 0)
		msthAddBox(sub, px, py, pz, w*0.55, bar, d, 0, yaw, 0.78)
		px, py, pz = xf(0, h*0.22, 0)
		msthAddBox(sub, px, py, pz, w*0.55, bar, d, 0, yaw, -0.78)
		px, py, pz = xf(0, -h*0.22, 0)
		msthAddBox(sub, px, py, pz, w*0.55, bar, d, 0, yaw, 0.78)
		px, py, pz = xf(0, -h*0.22, 0)
		msthAddBox(sub, px, py, pz, w*0.55, bar, d, 0, yaw, -0.78)
	default: // Stave + diagonal crossbar + twin horizontal ticks.
		msthAddBox(sub, cx, cy, cz, bar, h, d, 0, yaw, 0)
		msthAddBox(sub, cx, cy, cz, w*0.80, bar, d, 0, yaw, 0.48)
		px, py, pz := xf(0, h*0.36, 0)
		msthAddBox(sub, px, py, pz, w*0.55, bar, d, 0, yaw, 0)
		px, py, pz = xf(0, -h*0.36, 0)
		msthAddBox(sub, px, py, pz, w*0.55, bar, d, 0, yaw, 0)
	}
}

// msthAddCrystalSpire builds a double-terminated faceted crystal spire.
func msthAddCrystalSpire(sub *msthSubmesh, cx, cy, cz, r, h float64, sides int, rx, ry, rz float64) {
	if sides < 4 {
		sides = 4
	}
	halfH := h * 0.5
	shaftH := h * 0.24
	xf := func(p [3]float64) [3]float64 {
		q := msthRotateEuler(p, rx, ry, rz)
		return [3]float64{cx + q[0], cy + q[1], cz + q[2]}
	}
	botTip := xf([3]float64{0, -halfH, 0})
	topTip := xf([3]float64{0, halfH, 0})
	botRing := make([][3]float64, sides)
	topRing := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) / float64(sides) * 2 * math.Pi
		px := math.Cos(ang) * r
		pz := math.Sin(ang) * r
		botRing[i] = xf([3]float64{px, -shaftH, pz})
		topRing[i] = xf([3]float64{px, shaftH, pz})
	}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		sub.addQuadFlat(botRing[i], topRing[i], topRing[next], botRing[next])
		sub.addTriFlat(topRing[i], topTip, topRing[next], [2]float64{0, 0}, [2]float64{0.5, 1}, [2]float64{1, 0})
		sub.addTriFlat(botRing[next], botTip, botRing[i], [2]float64{1, 0}, [2]float64{0.5, 1}, [2]float64{0, 0})
	}
}

// -----------------------------------------------------------------------------
// Math, RNG, color, and atomic file helpers
// -----------------------------------------------------------------------------

type msthRNG struct {
	state uint64
}

func msthNewRNG(seed int64) *msthRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msthRNG{state: s}
}

func (r *msthRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msthRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func msthRotateEuler(v [3]float64, rx, ry, rz float64) [3]float64 {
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

func msthWrapAngle(a float64) float64 {
	for a > math.Pi {
		a -= 2 * math.Pi
	}
	for a < -math.Pi {
		a += 2 * math.Pi
	}
	return a
}

func msthMidAngle(a0, a1 float64) float64 {
	d := msthWrapAngle(a1 - a0)
	if d < 0 {
		d += 2 * math.Pi
	}
	return a0 + d*0.5
}

func msthLerpAngle(a0, a1, t float64) float64 {
	d := msthWrapAngle(a1 - a0)
	if d < 0 {
		d += 2 * math.Pi
	}
	return a0 + d*t
}

func msthSRGBToLinear(c float64) float64 {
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

func msthSRGB3(r, g, b float64) [3]float64 {
	return [3]float64{msthSRGBToLinear(r), msthSRGBToLinear(g), msthSRGBToLinear(b)}
}

func msthCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msthCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msthCleanZero(v[0]), msthCleanZero(v[1]), msthCleanZero(v[2])}
}

func msthWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshstonehenge-*.tmp")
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
