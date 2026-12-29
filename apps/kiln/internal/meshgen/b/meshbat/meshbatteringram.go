package meshbat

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
	mbtrDefaultStyle  = "covered"
	mbtrDefaultWidth  = 2.4
	mbtrDefaultDepth  = 5.6
	mbtrDefaultHeight = 3.2
	mbtrDefaultSwing  = 0.0
	mbtrDefaultSeed   = int64(1)
)

var MeshbatteringramCommand = &clikit.Command{
	Name:    "meshbatteringram",
	Summary: "Generate procedural medieval siege battering ram GLBs (covered, open, or war)",
	Define:  mbtrDefine,
}

type mbtrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Swing  float64
	Seed   int64
}

type mbtrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Swing     float64    `json:"swing"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbtrResult struct {
	clikit.Result
	mbtrReport
}

func mbtrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		swing   float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbtrDefaultStyle, "battering ram `style`: covered, open, or war")
	fs.Float64Var(&width, "width", mbtrDefaultWidth, "overall carriage `width` in meters [1.0, 12.0]")
	fs.Float64Var(&depth, "depth", mbtrDefaultDepth, "overall ram `depth` in meters [2.0, 24.0]")
	fs.Float64Var(&height, "height", mbtrDefaultHeight, "overall canopy or frame `height` in meters [1.2, 14.0]")
	fs.Float64Var(&swing, "swing", mbtrDefaultSwing, "ram beam swing `degrees` [-25, 25] (negative pullback, positive strike)")
	fs.Int64Var(&seed, "seed", mbtrDefaultSeed, "deterministic PRNG `seed` for timber wear, bolts, and ember variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh batteringram takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh batteringram needs -o <output.glb>")
		}

		normStyle := strings.ToLower(strings.TrimSpace(style))
		if !mbtrValidStyle(normStyle) {
			return clikit.Usagef("-style must be covered, open, or war, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 1.0 || width > 12.0 {
			return clikit.Usagef("-width must be finite and in [1.0, 12.0], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 2.0 || depth > 24.0 {
			return clikit.Usagef("-depth must be finite and in [2.0, 24.0], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 1.2 || height > 14.0 {
			return clikit.Usagef("-height must be finite and in [1.2, 14.0], got %v", height)
		}
		if math.IsNaN(swing) || math.IsInf(swing, 0) || swing < -25.0 || swing > 25.0 {
			return clikit.Usagef("-swing must be finite and in [-25, 25], got %v", swing)
		}

		opts := mbtrOptions{
			Style:  normStyle,
			Width:  width,
			Depth:  depth,
			Height: height,
			Swing:  swing,
			Seed:   seed,
		}

		rep, err := mbtrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbtrResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbatteringram"},
			mbtrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, swing=%.1fdeg, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Swing,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbtrValidStyle(s string) bool {
	switch s {
	case "covered", "open", "war":
		return true
	default:
		return false
	}
}

// =============================================================================
// Materials & Palette
// =============================================================================

type mbtrMaterials struct {
	oak    *mbtrSubmesh
	iron   *mbtrSubmesh
	bronze *mbtrSubmesh
	hide   *mbtrSubmesh
	rope   *mbtrSubmesh
	ember  *mbtrSubmesh
}

func mbtrNewMaterials() *mbtrMaterials {
	return &mbtrMaterials{
		oak:    &mbtrSubmesh{},
		iron:   &mbtrSubmesh{},
		bronze: &mbtrSubmesh{},
		hide:   &mbtrSubmesh{},
		rope:   &mbtrSubmesh{},
		ember:  &mbtrSubmesh{},
	}
}

func (m *mbtrMaterials) all() []*mbtrSubmesh {
	return []*mbtrSubmesh{m.oak, m.iron, m.bronze, m.hide, m.rope, m.ember}
}

type mbtrPalette struct {
	oakColor    [3]float64
	oakRough    float32
	ironColor   [3]float64
	ironRough   float32
	ironMetal   float32
	bronzeColor [3]float64
	bronzeRough float32
	bronzeMetal float32
	hideColor   [3]float64
	hideRough   float32
	ropeColor   [3]float64
	ropeRough   float32
	emberColor  [3]float64
	emberEmit   [3]float64
}

func mbtrPaletteForStyle(style string) mbtrPalette {
	switch style {
	case "open":
		return mbtrPalette{
			oakColor:    mbtrHexLinear(0x6e, 0x4b, 0x2b),
			oakRough:    0.85,
			ironColor:   mbtrHexLinear(0x32, 0x35, 0x3a),
			ironRough:   0.46,
			ironMetal:   0.86,
			bronzeColor: mbtrHexLinear(0x9a, 0x72, 0x38),
			bronzeRough: 0.36,
			bronzeMetal: 0.88,
			hideColor:   mbtrHexLinear(0x7c, 0x56, 0x38),
			hideRough:   0.88,
			ropeColor:   mbtrHexLinear(0xb6, 0x99, 0x67),
			ropeRough:   0.92,
			emberColor:  mbtrHexLinear(0xff, 0x52, 0x16),
			emberEmit:   [3]float64{2.4, 0.55, 0.08},
		}
	case "war":
		return mbtrPalette{
			oakColor:    mbtrHexLinear(0x30, 0x24, 0x1d),
			oakRough:    0.88,
			ironColor:   mbtrHexLinear(0x22, 0x24, 0x29),
			ironRough:   0.38,
			ironMetal:   0.92,
			bronzeColor: mbtrHexLinear(0x8a, 0x5d, 0x2a),
			bronzeRough: 0.34,
			bronzeMetal: 0.90,
			hideColor:   mbtrHexLinear(0x46, 0x2c, 0x22),
			hideRough:   0.86,
			ropeColor:   mbtrHexLinear(0x7d, 0x67, 0x49),
			ropeRough:   0.92,
			emberColor:  mbtrHexLinear(0xff, 0x48, 0x0e),
			emberEmit:   [3]float64{3.2, 0.68, 0.08},
		}
	default: // covered
		return mbtrPalette{
			oakColor:    mbtrHexLinear(0x5c, 0x3e, 0x24),
			oakRough:    0.84,
			ironColor:   mbtrHexLinear(0x2c, 0x30, 0x36),
			ironRough:   0.42,
			ironMetal:   0.88,
			bronzeColor: mbtrHexLinear(0xb0, 0x7e, 0x3c),
			bronzeRough: 0.32,
			bronzeMetal: 0.90,
			hideColor:   mbtrHexLinear(0x6d, 0x4a, 0x30),
			hideRough:   0.88,
			ropeColor:   mbtrHexLinear(0xae, 0x92, 0x62),
			ropeRough:   0.92,
			emberColor:  mbtrHexLinear(0xff, 0x52, 0x16),
			emberEmit:   [3]float64{2.4, 0.55, 0.08},
		}
	}
}

// =============================================================================
// Top-Level Build & GLB Export
// =============================================================================

func mbtrBuild(opts mbtrOptions) (*scenemodel.Built, mbtrReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbtrDefaultStyle
	}
	if !mbtrValidStyle(style) {
		return nil, mbtrReport{}, fmt.Errorf("gen mesh batteringram: unsupported style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 1.0 || opts.Width > 12.0 {
		return nil, mbtrReport{}, fmt.Errorf("gen mesh batteringram: width must be in [1.0, 12.0], got %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < 2.0 || opts.Depth > 24.0 {
		return nil, mbtrReport{}, fmt.Errorf("gen mesh batteringram: depth must be in [2.0, 24.0], got %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 1.2 || opts.Height > 14.0 {
		return nil, mbtrReport{}, fmt.Errorf("gen mesh batteringram: height must be in [1.2, 14.0], got %v", opts.Height)
	}
	if math.IsNaN(opts.Swing) || math.IsInf(opts.Swing, 0) || opts.Swing < -25.0 || opts.Swing > 25.0 {
		return nil, mbtrReport{}, fmt.Errorf("gen mesh batteringram: swing must be in [-25, 25], got %v", opts.Swing)
	}

	mats := mbtrNewMaterials()
	rng := mbtrNewRNG(opts.Seed)

	switch style {
	case "covered":
		mbtrBuildCovered(mats, opts, rng)
	case "open":
		mbtrBuildOpen(mats, opts, rng)
	case "war":
		mbtrBuildWar(mats, opts, rng)
	}

	mbtrGroundOnYZero(mats.all())

	pal := mbtrPaletteForStyle(style)
	matDefs := []struct {
		sub *mbtrSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.oak,
			mat: scenemodel.Material{
				Name:      "batteringram_oak_timber",
				BaseColor: math3d.Vec4{X: float32(pal.oakColor[0]), Y: float32(pal.oakColor[1]), Z: float32(pal.oakColor[2]), W: 1},
				Roughness: pal.oakRough,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.iron,
			mat: scenemodel.Material{
				Name:      "batteringram_forged_iron",
				BaseColor: math3d.Vec4{X: float32(pal.ironColor[0]), Y: float32(pal.ironColor[1]), Z: float32(pal.ironColor[2]), W: 1},
				Roughness: pal.ironRough,
				Metallic:  pal.ironMetal,
			},
		},
		{
			sub: mats.bronze,
			mat: scenemodel.Material{
				Name:      "batteringram_cast_bronze",
				BaseColor: math3d.Vec4{X: float32(pal.bronzeColor[0]), Y: float32(pal.bronzeColor[1]), Z: float32(pal.bronzeColor[2]), W: 1},
				Roughness: pal.bronzeRough,
				Metallic:  pal.bronzeMetal,
			},
		},
		{
			sub: mats.hide,
			mat: scenemodel.Material{
				Name:      "batteringram_weathered_hide",
				BaseColor: math3d.Vec4{X: float32(pal.hideColor[0]), Y: float32(pal.hideColor[1]), Z: float32(pal.hideColor[2]), W: 1},
				Roughness: pal.hideRough,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.rope,
			mat: scenemodel.Material{
				Name:      "batteringram_hemp_rope",
				BaseColor: math3d.Vec4{X: float32(pal.ropeColor[0]), Y: float32(pal.ropeColor[1]), Z: float32(pal.ropeColor[2]), W: 1},
				Roughness: pal.ropeRough,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.ember,
			mat: scenemodel.Material{
				Name:      "batteringram_ember_glow",
				BaseColor: math3d.Vec4{X: float32(pal.emberColor[0]), Y: float32(pal.emberColor[1]), Z: float32(pal.emberColor[2]), W: 1},
				Emissive:  math3d.Vec3{X: float32(pal.emberEmit[0]), Y: float32(pal.emberEmit[1]), Z: float32(pal.emberEmit[2])},
				Roughness: 0.35,
				Metallic:  0.05,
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
	node := scene3d.NewNode("battering_ram")
	if err := root.AddChild(node); err != nil {
		return nil, mbtrReport{}, fmt.Errorf("gen mesh batteringram: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"battering_ram": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "battering_ram",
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

	rep := mbtrReport{
		Style:     style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Swing:     opts.Swing,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbtrCleanVec3(bMin),
		BoundsMax: mbtrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbtrWriteGLB(outPath string, opts mbtrOptions) (mbtrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbtrReport{}, errors.New("gen mesh batteringram: output path is required")
	}
	built, rep, err := mbtrBuild(opts)
	if err != nil {
		return mbtrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbtrReport{}, fmt.Errorf("gen mesh batteringram: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbtrReport{}, fmt.Errorf("gen mesh batteringram: mkdir: %w", err)
	}
	if err := mbtrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbtrReport{}, fmt.Errorf("gen mesh batteringram: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// =============================================================================
// Style 1: Covered — Medieval Pitched-Roof Timber Siege Shed Battering Ram
// =============================================================================

func mbtrBuildCovered(m *mbtrMaterials, opts mbtrOptions, rng *mbtrRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	// Carriage proportions
	wheelR := math.Min(h*0.18, d*0.11)
	wheelW := math.Max(0.14, w*0.075)
	axleY := wheelR
	frameHalfW := w*0.5 - wheelW*0.75
	shedLen := d * 0.72
	shedHalfZ := shedLen * 0.5
	sillThick := math.Max(0.12, w*0.065)
	sillY := axleY + sillThick*0.65
	eaveY := h * 0.62
	ridgeY := h * 0.96
	postW := sillThick * 0.92

	// 1. Axles & 4 Heavy Iron-Rimmed Spoked Wheels
	axleZs := [2]float64{-shedHalfZ * 0.62, shedHalfZ * 0.62}
	for _, az := range axleZs {
		// Oak axle beam
		m.oak.addCylinder([3]float64{-w * 0.52, axleY, az}, [3]float64{w * 0.52, axleY, az}, wheelR*0.17, wheelR*0.17, 12, true, true)
		// Iron axle sleeves & linchpins
		for _, sx := range [2]float64{-1, 1} {
			wx := sx * (frameHalfW + wheelW*0.35)
			mbtrAddSpokedWheel(m, wx, axleY, az, wheelR, wheelW, 8, false, rng)
			m.iron.addCylinder([3]float64{wx + sx*wheelW*0.55, axleY, az}, [3]float64{wx + sx*(wheelW*0.72), axleY, az}, wheelR*0.13, wheelR*0.11, 10, true, true)
			m.iron.addBox(wx+sx*(wheelW*0.68), axleY, az, 0.025, wheelR*0.34, 0.03)
		}
	}

	// 2. Heavy Longitudinal Chassis Sills & Cross-Beams
	for _, sx := range [2]float64{-1, 1} {
		x := sx * frameHalfW
		m.oak.addBox(x, sillY, 0, sillThick, sillThick, shedLen+sillThick*1.6)
		// Iron corner strap plates & bolts
		for _, sz := range [2]float64{-1, 1} {
			bz := sz * (shedHalfZ + sillThick*0.3)
			m.iron.addBox(x, sillY, bz, sillThick*1.12, sillThick*1.12, sillThick*0.7)
			mbtrAddRivet(m.iron, x+sx*sillThick*0.58, sillY+sillThick*0.2, bz, sillThick*0.12)
			mbtrAddRivet(m.iron, x+sx*sillThick*0.58, sillY-sillThick*0.2, bz, sillThick*0.12)
		}
	}
	// Cross-ties at front, middle, rear (keep center low so ram clears above)
	crossZs := []float64{-shedHalfZ, -shedHalfZ * 0.62, shedHalfZ * 0.62, shedHalfZ}
	for _, cz := range crossZs {
		m.oak.addBox(0, sillY-sillThick*0.15, cz, frameHalfW*2.0+sillThick, sillThick*0.75, sillThick*0.85)
		for _, sx := range [2]float64{-1, 1} {
			m.iron.addBox(sx*frameHalfW, sillY-sillThick*0.15, cz, sillThick*1.08, sillThick*0.82, sillThick*0.92)
		}
	}

	// 3. Vertical Timber Posts, Knee Braces, Top Plates & Pitched Rafters
	postZs := []float64{-shedHalfZ, -shedHalfZ * 0.34, shedHalfZ * 0.34, shedHalfZ}
	eaveHalfW := frameHalfW * 0.96
	for idx, pz := range postZs {
		for _, sx := range [2]float64{-1, 1} {
			// Vertical / slightly inward-battered post
			p0 := [3]float64{sx * frameHalfW, sillY + sillThick*0.4, pz}
			p1 := [3]float64{sx * eaveHalfW, eaveY, pz}
			m.oak.addOrientedBox(p0, p1, postW, postW)

			// Iron base bracket
			m.iron.addBox(sx*frameHalfW, sillY+sillThick*0.75, pz, postW*1.18, postW*0.65, postW*1.18)

			// Diagonal knee brace from post to rafter / collar beam
			braceStart := [3]float64{sx * (eaveHalfW - postW*0.3), eaveY - (eaveY-sillY)*0.28, pz}
			braceEnd := [3]float64{sx * (eaveHalfW * 0.52), eaveY + (ridgeY-eaveY)*0.32, pz}
			m.oak.addOrientedBox(braceStart, braceEnd, postW*0.65, postW*0.65)

			// Pitched roof rafter from eave overhang to ridge
			rafterBot := [3]float64{sx * (eaveHalfW + w*0.09), eaveY - (ridgeY-eaveY)*0.14, pz}
			rafterTop := [3]float64{0, ridgeY, pz}
			m.oak.addOrientedBox(rafterBot, rafterTop, postW*0.85, postW*0.92)
		}
		// Horizontal collar beam (suspension beam for the chains on inner bays)
		collarY := eaveY + (ridgeY-eaveY)*0.28
		collarHalfW := eaveHalfW * (1.0 - 0.28)
		m.oak.addBox(0, collarY, pz, collarHalfW*2.0, postW*0.85, postW*0.85)
		// Iron ridge strap over apex
		m.iron.addBox(0, ridgeY+postW*0.2, pz, postW*1.4, postW*0.5, postW*1.1)
		if idx == 1 || idx == 2 {
			// Heavy iron chain shackle blocks under inner collar beams
			m.iron.addBox(0, collarY-postW*0.55, pz, postW*1.3, postW*0.6, postW*1.15)
		}
	}

	// Longitudinal eave plates & central ridge beam
	for _, sx := range [2]float64{-1, 1} {
		m.oak.addBox(sx*eaveHalfW, eaveY, 0, postW*0.95, postW*0.95, shedLen+postW*2.2)
	}
	m.oak.addBox(0, ridgeY, 0, postW*1.05, postW*1.15, shedLen+postW*2.8)
	// Iron ridge cap plates
	m.iron.addBox(0, ridgeY+postW*0.62, 0, postW*1.25, postW*0.22, shedLen+postW*2.9)

	// 4. Pitched Timber Roof Planking & Rawhide Protective Covering
	eaveX := eaveHalfW + w*0.11
	eaveDropY := eaveY - (ridgeY-eaveY)*0.16
	roofSlopeLen := math.Hypot(eaveX, ridgeY-eaveDropY)
	roofPlanks := 7
	for _, sx := range [2]float64{-1, 1} {
		for i := 0; i < roofPlanks; i++ {
			t0 := float64(i) / float64(roofPlanks)
			t1 := float64(i+1) / float64(roofPlanks)
			tm := 0.5 * (t0 + t1)
			jitter := (rng.float64() - 0.5) * 0.012
			x0 := sx * (eaveX * (1.0 - t0))
			y0 := eaveDropY + (ridgeY-eaveDropY)*t0 + postW*0.48
			x1 := sx * (eaveX * (1.0 - t1))
			y1 := eaveDropY + (ridgeY-eaveDropY)*t1 + postW*0.48
			// Timber plank running along Z
			plankThick := math.Max(0.045, w*0.024)
			plankSpan := roofSlopeLen/float64(roofPlanks) + 0.02
			_ = plankSpan
			// Build plank as oriented box across slope, extended along Z via multiple strips
			cx := 0.5 * (x0 + x1)
			cy := 0.5*(y0+y1) + jitter
			ang := math.Atan2(y1-y0, x1-x0)
			if sx > 0 {
				ang = math.Atan2(y0-y1, x0-x1)
			}
			mbtrAddRoofStrip(m.oak, cx, cy, 0, roofSlopeLen/float64(roofPlanks)*1.04, plankThick, shedLen+postW*2.4, sx, ang)

			// Draped fireproof rawhide panel over middle and upper roof courses
			if i >= 1 && i <= roofPlanks-1 {
				hideOff := plankThick*0.68 + 0.012
				nx := sx * (ridgeY - eaveDropY) / roofSlopeLen
				ny := eaveX / roofSlopeLen
				mbtrAddRoofStrip(m.hide, cx+nx*hideOff, cy+ny*hideOff, 0, roofSlopeLen/float64(roofPlanks)*0.96, 0.024, shedLen+postW*1.9, sx, ang)
			}
			_ = tm
		}
		// Iron roof battens holding hide down across the slope
		for _, bz := range []float64{-shedHalfZ * 0.82, 0, shedHalfZ * 0.82} {
			nx := sx * (ridgeY - eaveDropY) / roofSlopeLen
			ny := eaveX / roofSlopeLen
			off := postW*0.48 + math.Max(0.045, w*0.024)*0.85 + 0.032
			p0 := [3]float64{sx*eaveX + nx*off, eaveDropY + ny*off, bz}
			p1 := [3]float64{nx * off, ridgeY + ny*off, bz}
			m.iron.addOrientedBox(p0, p1, 0.04, 0.025)
		}
	}

	// 5. Protective Side Shield Skirts (Oak Planks + Hide Panels + Iron Straps)
	shieldBotY := sillY + sillThick*0.55
	shieldTopY := eaveY - postW*0.35
	shieldH := shieldTopY - shieldBotY
	sidePlanks := 4
	for _, sx := range [2]float64{-1, 1} {
		wallX := sx * (frameHalfW + postW*0.46)
		for p := 0; p < sidePlanks; p++ {
			py := shieldBotY + (float64(p)+0.5)*shieldH/float64(sidePlanks)
			m.oak.addBox(wallX, py, 0, 0.055, shieldH/float64(sidePlanks)*0.93, shedLen+postW*0.6)
		}
		// Rawhide outer shield panels in the 3 bays between posts
		for b := 0; b < 3; b++ {
			bz := 0.5 * (postZs[b] + postZs[b+1])
			bayLen := (postZs[b+1] - postZs[b]) * 0.82
			m.hide.addBox(wallX+sx*0.036, 0.5*(shieldBotY+shieldTopY), bz, 0.022, shieldH*0.84, bayLen)
			// Hemp lashings tying hide to side frame
			for _, lz := range [2]float64{-bayLen * 0.44, bayLen * 0.44} {
				m.rope.addCylinder([3]float64{wallX + sx*0.048, shieldBotY + shieldH*0.15, bz + lz},
					[3]float64{wallX + sx*0.048, shieldTopY - shieldH*0.15, bz + lz}, 0.016, 0.016, 6, true, true)
			}
		}
		// Two horizontal forged iron reinforcement bands along each flank
		for _, frac := range [2]float64{0.25, 0.75} {
			sy := shieldBotY + shieldH*frac
			m.iron.addBox(wallX+sx*0.045, sy, 0, 0.024, 0.055, shedLen+postW*0.8)
		}
	}

	// 6. Front Shield Bulkhead with Ram Port Opening
	frontZ := shedHalfZ + postW*0.45
	portHalfW := math.Max(0.32, w*0.20)
	portTopY := sillY + (eaveY-sillY)*0.72
	// Left & right front shield wings flanking the ram port
	wingW := frameHalfW - portHalfW
	if wingW > 0.08 {
		for _, sx := range [2]float64{-1, 1} {
			wx := sx * (portHalfW + wingW*0.5)
			m.oak.addBox(wx, 0.5*(shieldBotY+eaveY), frontZ, wingW, eaveY-shieldBotY, 0.07)
			m.iron.addBox(wx, 0.5*(shieldBotY+eaveY), frontZ+0.04, wingW*0.92, 0.05, 0.02)
		}
	}
	// Front gable infill above ram port
	gableSpan := eaveY - portTopY
	if gableSpan > 0.05 {
		m.oak.addBox(0, 0.5*(portTopY+eaveY), frontZ, portHalfW*2.0+0.08, gableSpan, 0.07)
	}
	// Triangular gable planks under the pitched roof
	gableCourses := 4
	for i := 0; i < gableCourses; i++ {
		f := (float64(i) + 0.5) / float64(gableCourses)
		gy := eaveY + (ridgeY-eaveY)*f
		gw := eaveHalfW * 2.0 * (1.0 - f)
		if gw > 0.12 {
			m.oak.addBox(0, gy, frontZ, gw, (ridgeY-eaveY)/float64(gableCourses)*0.96, 0.065)
		}
	}

	// 7. Suspended Oak Ram Log, Iron Bands, Suspension Chains & Sculpted Bronze Ram Head
	collarY := eaveY + (ridgeY-eaveY)*0.28
	ramRestY := sillY + (eaveY-sillY)*0.40
	chainPivotY := collarY - postW*0.55
	pendulumLen := math.Max(0.45, chainPivotY-ramRestY)
	swingRad := opts.Swing * math.Pi / 180.0
	swingDZ := pendulumLen * math.Sin(swingRad)
	swingDY := pendulumLen * (1.0 - math.Cos(swingRad))
	ramY := ramRestY + swingDY

	ramR := math.Min(w*0.115, h*0.095)
	ramBackZ := -d*0.44 + swingDZ
	ramFrontZ := d*0.38 + swingDZ

	// Main massive oak tree-trunk ram beam
	m.oak.addCylinder([3]float64{0, ramY, ramBackZ}, [3]float64{0, ramY, ramFrontZ}, ramR*0.92, ramR*1.04, 16, true, true)

	// Forged iron reinforcement bands along the ram beam
	bandCount := 6
	for i := 0; i < bandCount; i++ {
		t := 0.08 + 0.84*float64(i)/float64(bandCount-1)
		bz := ramBackZ + (ramFrontZ-ramBackZ)*t
		br := ramR * (0.92 + 0.12*t)
		m.iron.addCylinder([3]float64{0, ramY, bz - 0.045}, [3]float64{0, ramY, bz + 0.045}, br*1.06, br*1.06, 16, true, true)
		// Protruding rivets around each band
		for rIdx := 0; rIdx < 6; rIdx++ {
			ang := float64(rIdx) * math.Pi / 3.0
			mbtrAddRivet(m.iron, math.Cos(ang)*br*1.09, ramY+math.Sin(ang)*br*1.09, bz, ramR*0.09)
		}
	}

	// Rear crew grip handles on the ram log
	for _, sx := range [2]float64{-1, 1} {
		for _, gz := range [2]float64{ramBackZ + d*0.06, ramBackZ + d*0.16} {
			m.oak.addCylinder([3]float64{sx * ramR * 0.8, ramY, gz}, [3]float64{sx * (ramR + w*0.14), ramY, gz}, ramR*0.16, ramR*0.14, 8, true, true)
			m.iron.addCylinder([3]float64{sx * ramR * 0.9, ramY, gz}, [3]float64{sx * ramR * 1.15, ramY, gz}, ramR*0.21, ramR*0.21, 8, true, true)
		}
	}

	// Iron suspension chains hanging from the two inner collar beams
	chainAnchorZs := [2]float64{-shedHalfZ * 0.34, shedHalfZ * 0.34}
	for _, az := range chainAnchorZs {
		ramAttachZ := az + swingDZ
		// Saddle collar ring around ram log
		m.iron.addCylinder([3]float64{0, ramY, ramAttachZ - 0.06}, [3]float64{0, ramY, ramAttachZ + 0.06}, ramR*1.12, ramR*1.12, 16, true, true)
		for _, sx := range [2]float64{-1, 1} {
			topPt := [3]float64{sx * ramR * 1.15, chainPivotY, az}
			botPt := [3]float64{sx * ramR * 1.05, ramY + ramR*0.72, ramAttachZ}
			mbtrAddChain(m.iron, topPt, botPt, math.Max(0.022, ramR*0.13))
		}
	}

	// Sculpted Cast Bronze Ram-Head Cap with Curled Horns at the business end (+Z)
	mbtrAddBronzeRamHead(m, 0, ramY, ramFrontZ, ramR, d*0.14)
}

// =============================================================================
// Style 2: Open — Fast Field Wheeled A-Frame Siege Ram
// =============================================================================

func mbtrBuildOpen(m *mbtrMaterials, opts mbtrOptions, rng *mbtrRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	wheelR := math.Min(h*0.20, d*0.105)
	wheelW := math.Max(0.12, w*0.065)
	axleY := wheelR
	frameHalfW := w*0.46 - wheelW*0.6
	chassisLen := d * 0.66
	chassisHalfZ := chassisLen * 0.5
	sillThick := math.Max(0.11, w*0.058)
	sillY := axleY + sillThick*0.6
	apexY := h * 0.94

	// 1. Axles & 4 Solid Planked Wooden Wheels with Iron Rims
	axleZs := [2]float64{-chassisHalfZ * 0.66, chassisHalfZ * 0.66}
	for _, az := range axleZs {
		m.oak.addCylinder([3]float64{-w * 0.48, axleY, az}, [3]float64{w * 0.48, axleY, az}, wheelR*0.16, wheelR*0.16, 12, true, true)
		for _, sx := range [2]float64{-1, 1} {
			wx := sx * (frameHalfW + wheelW*0.35)
			mbtrAddSolidWheel(m, wx, axleY, az, wheelR, wheelW)
			m.iron.addCylinder([3]float64{wx + sx*wheelW*0.52, axleY, az}, [3]float64{wx + sx*wheelW*0.68, axleY, az}, wheelR*0.12, wheelR*0.10, 10, true, true)
		}
	}

	// 2. Open Longitudinal Skids & Bolted Crossbeams
	for _, sx := range [2]float64{-1, 1} {
		x := sx * frameHalfW
		m.oak.addBox(x, sillY, 0, sillThick, sillThick, chassisLen+sillThick*1.8)
		for _, sz := range [2]float64{-1, 1} {
			m.iron.addBox(x, sillY, sz*chassisHalfZ, sillThick*1.12, sillThick*1.12, sillThick*0.65)
		}
	}
	for _, cz := range []float64{-chassisHalfZ, chassisHalfZ} {
		m.oak.addBox(0, sillY-sillThick*0.15, cz, frameHalfW*2.0+sillThick, sillThick*0.72, sillThick*0.85)
	}

	// 3. Exposed Front & Rear A-Frame Timber Trestles + Upper Ridge Beam
	legW := sillThick * 0.92
	aFrameZs := [2]float64{-chassisHalfZ * 0.58, chassisHalfZ * 0.58}
	for _, az := range aFrameZs {
		for _, sx := range [2]float64{-1, 1} {
			p0 := [3]float64{sx * frameHalfW, sillY + sillThick*0.4, az}
			p1 := [3]float64{sx * legW * 0.35, apexY, az}
			m.oak.addOrientedBox(p0, p1, legW, legW)
			// Iron base shoe
			m.iron.addBox(sx*frameHalfW, sillY+sillThick*0.65, az, legW*1.18, legW*0.65, legW*1.18)
			// Diagonal longitudinal brace from A-frame mid-height down to sill end
			szDir := 1.0
			if az < 0 {
				szDir = -1.0
			}
			midPt := [3]float64{sx * (frameHalfW * 0.52), sillY + (apexY-sillY)*0.48, az}
			endPt := [3]float64{sx * frameHalfW, sillY + sillThick*0.4, szDir * chassisHalfZ * 0.96}
			m.oak.addOrientedBox(midPt, endPt, legW*0.72, legW*0.72)
		}
		// Collar cross-tie near top of A-frame
		tieY := sillY + (apexY-sillY)*0.78
		tieW := frameHalfW * 2.0 * (1.0 - 0.78) * 1.15
		m.oak.addBox(0, tieY, az, tieW, legW*0.78, legW*0.82)
		// Hemp rope lashings coiled around the A-frame apex
		for l := -1; l <= 1; l++ {
			m.rope.addCylinder([3]float64{-legW * 1.15, apexY - legW*0.3 + float64(l)*0.035, az},
				[3]float64{legW * 1.15, apexY - legW*0.3 + float64(l)*0.035, az}, legW*0.24, legW*0.24, 8, true, true)
		}
	}

	// Heavy ridge beam connecting front and rear A-frame apexes
	ridgeLen := chassisLen*0.72 + legW*2.4
	m.oak.addBox(0, apexY+legW*0.25, 0, legW*1.15, legW*1.15, ridgeLen)
	for _, az := range aFrameZs {
		m.iron.addBox(0, apexY+legW*0.25, az, legW*1.32, legW*1.28, legW*1.15)
	}

	// 4. Side Push-Handles & Low Guard Rails for Sprint Crew
	handleY := sillY + (apexY-sillY)*0.30
	for _, sx := range [2]float64{-1, 1} {
		// Longitudinal side guard rail between A-frame legs
		railX := sx * (frameHalfW * 0.72)
		m.oak.addBox(railX, handleY, 0, legW*0.62, legW*0.62, chassisLen*0.68)
		// 3 outward angled push-handles per side
		for _, hz := range []float64{-chassisHalfZ * 0.42, 0, chassisHalfZ * 0.42} {
			p0 := [3]float64{railX, handleY, hz}
			p1 := [3]float64{sx * (w * 0.50), handleY + 0.04, hz - 0.05}
			m.oak.addCylinder(p0, p1, legW*0.26, legW*0.22, 8, true, true)
			m.iron.addCylinder(p0, [3]float64{railX + sx*0.09, handleY, hz}, legW*0.31, legW*0.31, 8, true, true)
		}
	}

	// 5. Exposed Heavy Oak Ram Beam, Forged Iron Snout Band & Rope Sling Hangers
	ramRestY := sillY + (apexY-sillY)*0.36
	pivotY := apexY + legW*0.25
	pendulumLen := math.Max(0.4, pivotY-ramRestY)
	swingRad := opts.Swing * math.Pi / 180.0
	swingDZ := pendulumLen * math.Sin(swingRad)
	swingDY := pendulumLen * (1.0 - math.Cos(swingRad))
	ramY := ramRestY + swingDY

	ramR := math.Min(w*0.11, h*0.095)
	ramBackZ := -d*0.46 + swingDZ
	ramFrontZ := d*0.39 + swingDZ

	// Exposed oak ram beam
	m.oak.addCylinder([3]float64{0, ramY, ramBackZ}, [3]float64{0, ramY, ramFrontZ}, ramR*0.90, ramR*1.05, 16, true, true)

	// Forged iron reinforcement hoops along beam
	for i := 0; i < 5; i++ {
		t := 0.10 + 0.78*float64(i)/4.0
		bz := ramBackZ + (ramFrontZ-ramBackZ)*t
		br := ramR * (0.90 + 0.15*t)
		m.iron.addCylinder([3]float64{0, ramY, bz - 0.04}, [3]float64{0, ramY, bz + 0.04}, br*1.05, br*1.05, 14, true, true)
	}

	// Forged Iron Snout Cap (blunt beveled impact nose + riveted iron ribs)
	snoutLen := d * 0.12
	m.iron.addCylinder([3]float64{0, ramY, ramFrontZ - snoutLen*0.25}, [3]float64{0, ramY, ramFrontZ + snoutLen*0.65}, ramR*1.12, ramR*1.16, 16, true, true)
	m.iron.addCylinder([3]float64{0, ramY, ramFrontZ + snoutLen*0.65}, [3]float64{0, ramY, ramFrontZ + snoutLen}, ramR*1.16, ramR*0.78, 16, false, true)
	// Impact boss & 4 forged iron reinforcement ribs extending back onto the oak log
	m.iron.addSphere(0, ramY, ramFrontZ+snoutLen*0.95, ramR*0.76, ramR*0.76, ramR*0.36, 12, 8)
	for rIdx := 0; rIdx < 4; rIdx++ {
		ang := float64(rIdx)*math.Pi*0.5 + math.Pi*0.25
		cx := math.Cos(ang) * ramR * 1.08
		cy := ramY + math.Sin(ang)*ramR*1.08
		m.iron.addOrientedBox([3]float64{cx, cy, ramFrontZ - snoutLen*1.2}, [3]float64{cx, cy, ramFrontZ + snoutLen*0.65}, ramR*0.18, ramR*0.12)
		mbtrAddRivet(m.iron, cx*1.06, ramY+(cy-ramY)*1.06, ramFrontZ-snoutLen*0.8, ramR*0.09)
	}

	// Hemp Rope Sling Hangers cradling the ram from the ridge beam
	slingZs := [2]float64{-chassisHalfZ * 0.36, chassisHalfZ * 0.36}
	ropeR := math.Max(0.022, ramR*0.14)
	for _, sz := range slingZs {
		ramAttachZ := sz + swingDZ
		// Rope wrap collar around ridge beam
		for wIdx := -1; wIdx <= 1; wIdx++ {
			m.rope.addBox(0, pivotY, sz+float64(wIdx)*ropeR*2.1, legW*1.32, legW*1.32, ropeR*1.8)
		}
		// Rope cradle collar around ram log
		for wIdx := -1; wIdx <= 1; wIdx++ {
			m.rope.addCylinder([3]float64{0, ramY, ramAttachZ + float64(wIdx)*ropeR*2.0 - ropeR},
				[3]float64{0, ramY, ramAttachZ + float64(wIdx)*ropeR*2.0 + ropeR}, ramR*1.14, ramR*1.14, 14, true, true)
		}
		// Double-strand rope slings on left & right sides
		for _, sx := range [2]float64{-1, 1} {
			for _, dz := range [2]float64{-ropeR * 1.4, ropeR * 1.4} {
				pTop := [3]float64{sx * legW * 0.55, pivotY - legW*0.45, sz + dz}
				pBot := [3]float64{sx * ramR * 1.05, ramY + ramR*0.4, ramAttachZ + dz}
				m.rope.addCylinder(pTop, pBot, ropeR, ropeR, 8, true, true)
			}
		}
	}

	// Rear haul ropes & hide bumper pad at rear of ram
	m.hide.addCylinder([3]float64{0, ramY, ramBackZ - 0.04}, [3]float64{0, ramY, ramBackZ + 0.05}, ramR*0.96, ramR*0.96, 12, true, true)
	for _, sx := range [2]float64{-1, 1} {
		jitter := (rng.float64() - 0.5) * 0.06
		m.rope.addCylinder([3]float64{sx * ramR * 0.6, ramY - ramR*0.2, ramBackZ + 0.1},
			[3]float64{sx * (ramR + w*0.16), ramY - ramR*0.9 + jitter, ramBackZ - d*0.06}, ropeR*0.85, ropeR*0.85, 8, true, true)
	}
}

// =============================================================================
// Style 3: War — Colossal Dark-Fantasy Grond-Style Armored Siege War-Ram
// =============================================================================

func mbtrBuildWar(m *mbtrMaterials, opts mbtrOptions, rng *mbtrRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	wheelR := math.Min(h*0.185, d*0.095)
	wheelW := math.Max(0.16, w*0.08)
	axleY := wheelR
	frameHalfW := w*0.48 - wheelW*0.72
	bodyLen := d * 0.74
	bodyHalfZ := bodyLen * 0.5
	sillThick := math.Max(0.14, w*0.072)
	sillY := axleY + sillThick*0.7
	archBaseY := sillY + sillThick*0.5
	archPeakY := h * 0.94

	// 1. 3 Heavy Axles & 6 Spiked Iron Siege Wheels
	axleZs := [3]float64{-bodyHalfZ * 0.72, 0.0, bodyHalfZ * 0.72}
	for _, az := range axleZs {
		m.iron.addCylinder([3]float64{-w * 0.52, axleY, az}, [3]float64{w * 0.52, axleY, az}, wheelR*0.20, wheelR*0.20, 12, true, true)
		for _, sx := range [2]float64{-1, 1} {
			wx := sx * (frameHalfW + wheelW*0.36)
			mbtrAddSpokedWheel(m, wx, axleY, az, wheelR, wheelW, 8, true, rng)
			// Spiked hub cap
			m.iron.addCone([3]float64{wx + sx*wheelW*0.52, axleY, az}, [3]float64{wx + sx*(wheelW*1.05), axleY, az}, wheelR*0.24, 8)
		}
	}

	// 2. Massive Iron-Plated War Carriage Chassis
	for _, sx := range [2]float64{-1, 1} {
		x := sx * frameHalfW
		m.oak.addBox(x, sillY, 0, sillThick, sillThick*1.15, bodyLen+sillThick*1.8)
		// Riveted iron armor plating sheathing outer chassis flanks
		m.iron.addBox(x+sx*sillThick*0.56, sillY+sillThick*0.1, 0, 0.04, sillThick*1.35, bodyLen+sillThick*2.0)
		// Armored wheel skirts / side battlements
		skirtH := (archPeakY - archBaseY) * 0.34
		m.iron.addBox(x+sx*sillThick*0.58, archBaseY+skirtH*0.5, 0, 0.045, skirtH, bodyLen*0.96)
		m.hide.addBox(x+sx*sillThick*0.38, archBaseY+skirtH*0.5, 0, 0.03, skirtH*0.86, bodyLen*0.90)
		// Row of bronze/iron rivets along side armor
		for i := 0; i < 9; i++ {
			rz := -bodyHalfZ*0.88 + bodyLen*0.88*float64(i)/4.0*0.5
			mbtrAddRivet(m.bronze, x+sx*(sillThick*0.62), archBaseY+skirtH*0.82, rz, sillThick*0.14)
		}
	}
	for _, cz := range []float64{-bodyHalfZ, -bodyHalfZ * 0.36, bodyHalfZ * 0.36, bodyHalfZ} {
		m.oak.addBox(0, sillY-sillThick*0.15, cz, frameHalfW*2.0+sillThick, sillThick*0.85, sillThick*0.95)
		m.iron.addBox(0, sillY-sillThick*0.15, cz, frameHalfW*2.0+sillThick*1.2, sillThick*0.90, sillThick*0.35)
	}

	// 3. Iron-Clad Gothic Arch Canopy (4 Pointed Arch Ribs + Armored Carapace + Ridge Spikes)
	archZs := [4]float64{-bodyHalfZ * 0.86, -bodyHalfZ * 0.28, bodyHalfZ * 0.28, bodyHalfZ * 0.86}
	archSegs := 7
	ribThick := math.Max(0.11, w*0.055)
	archPts := make([][2]float64, archSegs+1)
	for i := 0; i <= archSegs; i++ {
		t := float64(i) / float64(archSegs)
		// Pointed gothic profile: rises steeply then curves inward to a sharp apex
		ang := t * (math.Pi * 0.5)
		px := frameHalfW * math.Pow(math.Cos(ang), 0.78)
		py := archBaseY + (archPeakY-archBaseY)*math.Pow(math.Sin(ang), 0.82)
		archPts[i] = [2]float64{px, py}
	}

	for _, az := range archZs {
		for _, sx := range [2]float64{-1, 1} {
			for i := 0; i < archSegs; i++ {
				p0 := [3]float64{sx * archPts[i][0], archPts[i][1], az}
				p1 := [3]float64{sx * archPts[i+1][0], archPts[i+1][1], az}
				// Oak inner rib + iron outer armor cladding
				m.oak.addOrientedBox(p0, p1, ribThick*0.88, ribThick*0.95)
				p0Out := [3]float64{sx * (archPts[i][0] + ribThick*0.32), archPts[i][1] + ribThick*0.18, az}
				p1Out := [3]float64{sx * (archPts[i+1][0] + ribThick*0.32), archPts[i+1][1] + ribThick*0.18, az}
				m.iron.addOrientedBox(p0Out, p1Out, ribThick*0.52, ribThick*1.12)
			}
		}
		// Gothic apex iron crown & shackle block
		m.iron.addBox(0, archPeakY, az, ribThick*1.6, ribThick*1.2, ribThick*1.4)
		m.iron.addCone([3]float64{0, archPeakY + ribThick*0.5, az}, [3]float64{0, archPeakY + ribThick*2.1, az}, ribThick*0.42, 6)
	}

	// Longitudinal armored carapace plates spanning across the gothic arches
	for _, sx := range [2]float64{-1, 1} {
		for i := 2; i < archSegs; i++ {
			x0, y0 := sx*archPts[i][0], archPts[i][1]
			x1, y1 := sx*archPts[i+1][0], archPts[i+1][1]
			cx := 0.5 * (x0 + x1)
			cy := 0.5 * (y0 + y1)
			segLen := math.Hypot(x1-x0, y1-y0)
			ang := math.Atan2(y1-y0, x1-x0)
			if sx > 0 {
				ang = math.Atan2(y0-y1, x0-x1)
			}
			// Iron carapace plate with slight overlap
			mbtrAddRoofStrip(m.iron, cx, cy, 0, segLen*1.08, 0.048, bodyLen*0.92, sx, ang)
			// Bronze decorative trim rib on mid-arch seam
			if i == archSegs-2 {
				mbtrAddRoofStrip(m.bronze, cx+sx*0.03, cy+0.02, 0, segLen*0.26, 0.04, bodyLen*0.94, sx, ang)
			}
		}
	}
	// Heavy iron ridge spine beam with jagged dorsal crest spikes
	m.iron.addBox(0, archPeakY+ribThick*0.1, 0, ribThick*1.2, ribThick*0.95, bodyLen*0.96)
	crestSpikes := 7
	for i := 0; i < crestSpikes; i++ {
		sz := -bodyHalfZ*0.78 + bodyLen*0.78*float64(i)/float64(crestSpikes-1)
		m.iron.addCone([3]float64{0, archPeakY + ribThick*0.5, sz}, [3]float64{0, archPeakY + ribThick*1.7, sz + 0.08}, ribThick*0.30, 6)
	}

	// 4. 4 Glowing Ember Braziers mounted at the carriage corners
	brazierR := math.Max(0.14, w*0.075)
	brazierY := archBaseY + (archPeakY-archBaseY)*0.44
	for _, sx := range [2]float64{-1, 1} {
		for _, sz := range [2]float64{-1, 1} {
			bx := sx * (frameHalfW + brazierR*1.05)
			bz := sz * (bodyHalfZ * 0.84)
			// Iron support bracket arm from frame to brazier
			m.iron.addOrientedBox([3]float64{sx * frameHalfW, brazierY - brazierR*0.5, bz}, [3]float64{bx, brazierY - brazierR*0.2, bz}, 0.045, 0.055)
			mbtrAddEmberBrazier(m, bx, brazierY, bz, brazierR, rng)
		}
	}

	// 5. Massive Suspended War Ram Beam, Heavy Link Chains & Wolf/Dragon-Jawed Forged Iron Ram Head
	ramRestY := sillY + (archPeakY-sillY)*0.36
	pivotY := archPeakY - ribThick*0.6
	pendulumLen := math.Max(0.5, pivotY-ramRestY)
	swingRad := opts.Swing * math.Pi / 180.0
	swingDZ := pendulumLen * math.Sin(swingRad)
	swingDY := pendulumLen * (1.0 - math.Cos(swingRad))
	ramY := ramRestY + swingDY

	ramR := math.Min(w*0.135, h*0.11)
	ramBackZ := -d*0.44 + swingDZ
	ramFrontZ := d*0.34 + swingDZ

	// Colossal charred-oak war beam sheathed in forged iron strapping
	m.oak.addCylinder([3]float64{0, ramY, ramBackZ}, [3]float64{0, ramY, ramFrontZ}, ramR*0.94, ramR*1.08, 16, true, true)
	for i := 0; i < 6; i++ {
		t := 0.08 + 0.84*float64(i)/5.0
		bz := ramBackZ + (ramFrontZ-ramBackZ)*t
		br := ramR * (0.94 + 0.14*t)
		m.iron.addCylinder([3]float64{0, ramY, bz - 0.06}, [3]float64{0, ramY, bz + 0.06}, br*1.08, br*1.08, 16, true, true)
		if i%2 == 1 {
			m.bronze.addCylinder([3]float64{0, ramY, bz - 0.02}, [3]float64{0, ramY, bz + 0.02}, br*1.11, br*1.11, 16, true, true)
		}
	}
	// Longitudinal forged iron armor splines along the beam
	for rIdx := 0; rIdx < 4; rIdx++ {
		ang := float64(rIdx)*math.Pi*0.5 + math.Pi*0.25
		sx := math.Cos(ang) * ramR * 1.02
		sy := ramY + math.Sin(ang)*ramR*1.02
		m.iron.addOrientedBox([3]float64{sx, sy, ramBackZ + d*0.04}, [3]float64{sx, sy, ramFrontZ}, ramR*0.18, ramR*0.12)
	}

	// Heavy link iron suspension chains from inner gothic arches
	for _, az := range [2]float64{-bodyHalfZ * 0.28, bodyHalfZ * 0.28} {
		ramAttachZ := az + swingDZ
		m.iron.addCylinder([3]float64{0, ramY, ramAttachZ - 0.075}, [3]float64{0, ramY, ramAttachZ + 0.075}, ramR*1.16, ramR*1.16, 16, true, true)
		for _, sx := range [2]float64{-1, 1} {
			topPt := [3]float64{sx * ramR * 1.22, pivotY, az}
			botPt := [3]float64{sx * ramR * 1.10, ramY + ramR*0.75, ramAttachZ}
			mbtrAddChain(m.iron, topPt, botPt, math.Max(0.032, ramR*0.16))
		}
	}

	// Colossal Wolf/Dragon-Jawed Forged Iron Ram Head with Glowing Maw
	mbtrAddWarJawHead(m, 0, ramY, ramFrontZ, ramR, d*0.18)
}

// =============================================================================
// Specialized Siege Component Builders
// =============================================================================

func mbtrAddSpokedWheel(m *mbtrMaterials, cx, cy, cz, radius, width float64, spokes int, spiked bool, rng *mbtrRNG) {
	halfW := width * 0.5
	rimThick := radius * 0.16
	tireThick := radius * 0.06
	hubR := radius * 0.24
	felloeIn := radius - rimThick - tireThick
	felloeOut := radius - tireThick

	// Wooden felloe ring (oak) + outer forged iron tire band
	mbtrAddWheelRing(m.oak, cx, cy, cz, felloeIn, felloeOut, halfW*0.94, 20)
	mbtrAddWheelRing(m.iron, cx, cy, cz, felloeOut, radius, halfW, 20)

	// Central wooden hub + iron hub collars
	m.oak.addCylinder([3]float64{cx - halfW*1.18, cy, cz}, [3]float64{cx + halfW*1.18, cy, cz}, hubR, hubR, 14, true, true)
	m.iron.addCylinder([3]float64{cx - halfW*1.24, cy, cz}, [3]float64{cx - halfW*0.92, cy, cz}, hubR*1.08, hubR*1.08, 14, true, true)
	m.iron.addCylinder([3]float64{cx + halfW*0.92, cy, cz}, [3]float64{cx + halfW*1.24, cy, cz}, hubR*1.08, hubR*1.08, 14, true, true)

	// Radial spokes
	spokeR := radius * 0.065
	spokeSub := m.oak
	if spiked {
		spokeSub = m.iron
	}
	for i := 0; i < spokes; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(spokes)
		dy := math.Cos(ang)
		dz := math.Sin(ang)
		p0 := [3]float64{cx, cy + dy*hubR*0.85, cz + dz*hubR*0.85}
		p1 := [3]float64{cx, cy + dy*(felloeIn+0.02), cz + dz*(felloeIn+0.02)}
		spokeSub.addCylinder(p0, p1, spokeR, spokeR*0.85, 6, false, false)
	}

	// Radial war-wheel rim spikes
	if spiked {
		spikeCount := 12
		spikeLen := radius * 0.16
		for i := 0; i < spikeCount; i++ {
			ang := float64(i)*2.0*math.Pi/float64(spikeCount) + (rng.float64()-0.5)*0.02
			dy := math.Cos(ang)
			dz := math.Sin(ang)
			p0 := [3]float64{cx, cy + dy*(radius-0.01), cz + dz*(radius-0.01)}
			p1 := [3]float64{cx, cy + dy*(radius+spikeLen), cz + dz*(radius+spikeLen)}
			m.iron.addCone(p0, p1, width*0.24, 5)
		}
	}
}

func mbtrAddSolidWheel(m *mbtrMaterials, cx, cy, cz, radius, width float64) {
	halfW := width * 0.5
	tireThick := radius * 0.07
	hubR := radius * 0.25

	// Solid wooden disk
	m.oak.addCylinder([3]float64{cx - halfW*0.92, cy, cz}, [3]float64{cx + halfW*0.92, cy, cz}, radius-tireThick, radius-tireThick, 20, true, true)
	// Outer forged iron tire
	mbtrAddWheelRing(m.iron, cx, cy, cz, radius-tireThick, radius, halfW, 20)
	// Central iron hub boss & 4 iron reinforcement straps on both faces
	m.iron.addCylinder([3]float64{cx - halfW*1.2, cy, cz}, [3]float64{cx + halfW*1.2, cy, cz}, hubR, hubR, 12, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		dy := math.Cos(ang)
		dz := math.Sin(ang)
		for _, sx := range [2]float64{-1, 1} {
			fx := cx + sx*(halfW*0.96)
			p0 := [3]float64{fx, cy + dy*hubR*0.9, cz + dz*hubR*0.9}
			p1 := [3]float64{fx, cy + dy*(radius-tireThick*0.8), cz + dz*(radius-tireThick*0.8)}
			m.iron.addOrientedBox(p0, p1, 0.024, radius*0.09)
		}
	}
}

// mbtrAddBronzeRamHead sculpts a cast bronze ram-head cap with muzzle, brow ridge,
// cheekbones, and swept helical curled ram horns.
func mbtrAddBronzeRamHead(m *mbtrMaterials, cx, cy, zBase, ramR, headLen float64) {
	// Heavy bronze collar socket sheathing the oak beam
	m.bronze.addCylinder([3]float64{cx, cy, zBase - headLen*0.22}, [3]float64{cx, cy, zBase + headLen*0.18}, ramR*1.12, ramR*1.18, 16, true, true)
	// Iron collar rivets
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		mbtrAddRivet(m.iron, cx+math.Cos(ang)*ramR*1.15, cy+math.Sin(ang)*ramR*1.15, zBase-headLen*0.08, ramR*0.08)
	}

	// Cranium dome & tapered snout muzzle
	m.bronze.addSphere(cx, cy+ramR*0.14, zBase+headLen*0.30, ramR*1.08, ramR*1.04, headLen*0.34, 14, 10)
	m.bronze.addCylinder([3]float64{cx, cy - ramR*0.05, zBase + headLen*0.25}, [3]float64{cx, cy - ramR*0.22, zBase + headLen*0.92}, ramR*0.88, ramR*0.52, 12, true, true)
	// Blunt armored nose plate
	m.bronze.addSphere(cx, cy-ramR*0.22, zBase+headLen*0.92, ramR*0.54, ramR*0.46, ramR*0.30, 10, 8)
	// Heavy sculpted brow ridge & cheek plates
	m.bronze.addBox(cx, cy+ramR*0.52, zBase+headLen*0.46, ramR*1.65, ramR*0.36, headLen*0.26)
	for _, sx := range [2]float64{-1, 1} {
		// Cheekbone / eye socket bosses
		m.bronze.addSphere(cx+sx*ramR*0.62, cy+ramR*0.18, zBase+headLen*0.48, ramR*0.30, ramR*0.28, ramR*0.34, 8, 6)
		m.iron.addSphere(cx+sx*ramR*0.68, cy+ramR*0.24, zBase+headLen*0.54, ramR*0.14, ramR*0.14, ramR*0.14, 6, 6)

		// Sweeping curled ram horns along left and right sides
		hornPts := make([][3]float64, 14)
		hornRads := make([]float64, 14)
		for i := 0; i < 14; i++ {
			t := float64(i) / 13.0
			// Spiral out from forehead, sweep backward, curl downward and forward in a classic ram-horn volute
			theta := t * 1.45 * math.Pi
			curlR := ramR * (0.95 + 0.35*math.Sin(t*math.Pi))
			hx := cx + sx*(ramR*0.52+ramR*0.95*math.Sin(t*math.Pi*0.75)+t*ramR*0.32)
			hy := cy + ramR*0.52 + math.Sin(theta)*curlR*0.72 - t*ramR*0.48
			hz := zBase + headLen*0.38 - (1.0-math.Cos(theta))*curlR*0.82
			hornPts[i] = [3]float64{hx, hy, hz}
			hornRads[i] = ramR * (0.34*(1.0-0.78*t) + 0.04)
		}
		mbtrAddTubeSweep(m.bronze, hornPts, hornRads, 8)
	}
}

// mbtrAddWarJawHead sculpts a colossal Grond-style wolf/dragon-jawed forged iron ram head
// with upper/lower armored jaws, sharp forged fangs, swept iron horns, and an ember throat glow.
func mbtrAddWarJawHead(m *mbtrMaterials, cx, cy, zBase, ramR, headLen float64) {
	// Massive armored neck collar
	m.iron.addCylinder([3]float64{cx, cy, zBase - headLen*0.20}, [3]float64{cx, cy, zBase + headLen*0.18}, ramR*1.20, ramR*1.32, 16, true, true)
	m.bronze.addCylinder([3]float64{cx, cy, zBase - headLen*0.12}, [3]float64{cx, cy, zBase - headLen*0.02}, ramR*1.26, ramR*1.28, 16, true, true)

	// Upper cranium & snarling wolf/dragon snout
	m.iron.addBox(cx, cy+ramR*0.42, zBase+headLen*0.32, ramR*2.0, ramR*1.12, headLen*0.46)
	m.iron.addOrientedBox([3]float64{cx, cy + ramR*0.48, zBase + headLen*0.46}, [3]float64{cx, cy + ramR*0.26, zBase + headLen*1.02}, ramR*1.35, ramR*0.64)
	// Nose bridge crest & bronze brow horns
	m.bronze.addOrientedBox([3]float64{cx, cy + ramR*0.92, zBase + headLen*0.22}, [3]float64{cx, cy + ramR*0.62, zBase + headLen*0.96}, ramR*0.36, ramR*0.22)

	// Lower armored jaw angled slightly open
	m.iron.addOrientedBox([3]float64{cx, cy - ramR*0.52, zBase + headLen*0.26}, [3]float64{cx, cy - ramR*0.68, zBase + headLen*0.92}, ramR*1.18, ramR*0.42)

	// Glowing furnace ember core deep inside the open maw + glowing eyes
	m.ember.addSphere(cx, cy-ramR*0.08, zBase+headLen*0.48, ramR*0.58, ramR*0.42, headLen*0.22, 10, 8)
	for _, sx := range [2]float64{-1, 1} {
		m.ember.addSphere(cx+sx*ramR*0.78, cy+ramR*0.58, zBase+headLen*0.44, ramR*0.18, ramR*0.14, ramR*0.20, 8, 6)
	}

	// Rows of sharp forged iron fangs on upper and lower jaws
	for _, sx := range [2]float64{-1, 1} {
		for f := 0; f < 4; f++ {
			ft := float64(f) / 3.0
			fz := zBase + headLen*(0.52+0.38*ft)
			fx := cx + sx*(ramR*(0.56-0.12*ft))
			fangLen := ramR * (0.36 + 0.14*ft)
			// Upper fang pointing down
			m.iron.addCone([3]float64{fx, cy + ramR*0.12, fz}, [3]float64{fx, cy + ramR*0.12 - fangLen, fz + ramR*0.05}, ramR*0.12, 5)
			// Lower fang pointing up
			m.iron.addCone([3]float64{fx * 0.92, cy - ramR*0.48, fz - headLen*0.04}, [3]float64{fx * 0.92, cy - ramR*0.48 + fangLen*0.85, fz}, ramR*0.11, 5)
		}

		// Swept-back jagged war horns / wolf-ear armor fins
		hornPts := make([][3]float64, 10)
		hornRads := make([]float64, 10)
		for i := 0; i < 10; i++ {
			t := float64(i) / 9.0
			hx := cx + sx*(ramR*0.75+t*ramR*1.15)
			hy := cy + ramR*0.78 + t*ramR*0.95 - t*t*ramR*0.28
			hz := zBase + headLen*0.26 - t*headLen*0.62
			hornPts[i] = [3]float64{hx, hy, hz}
			hornRads[i] = ramR * (0.30*(1.0-0.82*t) + 0.03)
		}
		mbtrAddTubeSweep(m.iron, hornPts, hornRads, 7)
	}
}

func mbtrAddEmberBrazier(m *mbtrMaterials, cx, cy, cz, r float64, rng *mbtrRNG) {
	// Iron bowl base & upper rim ring
	m.iron.addCylinder([3]float64{cx, cy - r*0.85, cz}, [3]float64{cx, cy - r*0.45, cz}, r*0.38, r*0.82, 10, true, true)
	m.iron.addCylinder([3]float64{cx, cy + r*0.28, cz}, [3]float64{cx, cy + r*0.42, cz}, r*1.05, r*1.05, 12, true, true)
	// Vertical cage ribs
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		p0 := [3]float64{cx + math.Cos(ang)*r*0.76, cy - r*0.45, cz + math.Sin(ang)*r*0.76}
		p1 := [3]float64{cx + math.Cos(ang)*r*1.02, cy + r*0.36, cz + math.Sin(ang)*r*1.02}
		m.iron.addCylinder(p0, p1, r*0.09, r*0.09, 5, false, false)
	}
	// Glowing ember coal mound inside the cage
	m.ember.addSphere(cx, cy+r*0.08, cz, r*0.78, r*0.48, r*0.78, 10, 6)
	for i := 0; i < 5; i++ {
		ang := float64(i)*2.0*math.Pi/5.0 + rng.float64()*0.3
		dist := r * (0.28 + 0.25*rng.float64())
		cr := r * (0.22 + 0.12*rng.float64())
		m.ember.addSphere(cx+math.Cos(ang)*dist, cy+r*0.34+rng.float64()*r*0.14, cz+math.Sin(ang)*dist, cr, cr*0.8, cr, 6, 5)
	}
}

func mbtrAddChain(s *mbtrSubmesh, p0, p1 [3]float64, tubeR float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-4 {
		return
	}
	linkStep := tubeR * 3.4
	count := int(math.Round(dist / linkStep))
	if count < 2 {
		count = 2
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	// Build orthonormal frame perpendicular to chain axis
	refX, refY, refZ := 1.0, 0.0, 0.0
	if math.Abs(ux) > 0.9 {
		refX, refY, refZ = 0.0, 0.0, 1.0
	}
	bx, by, bz := mbtrNormalize3(mbtrCross3(ux, uy, uz, refX, refY, refZ))
	tx, ty, tz := mbtrNormalize3(mbtrCross3(bx, by, bz, ux, uy, uz))

	rx := tubeR * 2.1
	ry := tubeR * 1.45
	for i := 0; i < count; i++ {
		f := (float64(i) + 0.5) / float64(count)
		cx := p0[0] + dx*f
		cy := p0[1] + dy*f
		cz := p0[2] + dz*f
		// Alternate link orientation by 90 degrees around the chain axis
		lx, ly, lz := bx, by, bz
		if i%2 == 1 {
			lx, ly, lz = tx, ty, tz
		}
		// Build rectangular-stadium link from 4 short cylinder sides
		a0 := [3]float64{cx - ux*rx + lx*ry, cy - uy*rx + ly*ry, cz - uz*rx + lz*ry}
		a1 := [3]float64{cx + ux*rx + lx*ry, cy + uy*rx + ly*ry, cz + uz*rx + lz*ry}
		b0 := [3]float64{cx - ux*rx - lx*ry, cy - uy*rx - ly*ry, cz - uz*rx - lz*ry}
		b1 := [3]float64{cx + ux*rx - lx*ry, cy + uy*rx - ly*ry, cz + uz*rx - lz*ry}
		s.addCylinder(a0, a1, tubeR, tubeR, 6, true, true)
		s.addCylinder(b0, b1, tubeR, tubeR, 6, true, true)
		s.addCylinder(a0, b0, tubeR, tubeR, 6, true, true)
		s.addCylinder(a1, b1, tubeR, tubeR, 6, true, true)
	}
}

func mbtrAddRivet(s *mbtrSubmesh, cx, cy, cz, r float64) {
	s.addSphere(cx, cy, cz, r, r, r, 6, 4)
}

func mbtrAddRoofStrip(s *mbtrSubmesh, cx, cy, cz, spanSlope, thick, lenZ, sideSign, angle float64) {
	// Local box of size (spanSlope, thick, lenZ) rotated around Z by angle
	c, sn := math.Cos(angle), math.Sin(angle)
	if sideSign > 0 {
		// Ensure consistent outward orientation on +X roof slope
		c, sn = math.Cos(angle), math.Sin(angle)
	}
	hx := spanSlope * 0.5
	hy := thick * 0.5
	hz := lenZ * 0.5
	pt := func(lx, ly, lz float64) [3]float64 {
		rx := lx*c - ly*sn
		ry := lx*sn + ly*c
		return [3]float64{cx + rx, cy + ry, cz + lz}
	}
	v000 := pt(-hx, -hy, -hz)
	v100 := pt(hx, -hy, -hz)
	v110 := pt(hx, hy, -hz)
	v010 := pt(-hx, hy, -hz)
	v001 := pt(-hx, -hy, hz)
	v101 := pt(hx, -hy, hz)
	v111 := pt(hx, hy, hz)
	v011 := pt(-hx, hy, hz)

	s.addQuadFlat(v001, v101, v111, v011)
	s.addQuadFlat(v100, v000, v010, v110)
	s.addQuadFlat(v011, v111, v110, v010)
	s.addQuadFlat(v000, v100, v101, v001)
	s.addQuadFlat(v101, v100, v110, v111)
	s.addQuadFlat(v000, v001, v011, v010)
}

func mbtrAddWheelRing(s *mbtrSubmesh, cx, cy, cz, innerR, outerR, halfW float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Wheel lies in YZ plane, width along X
		iL0 := [3]float64{cx - halfW, cy + c0*innerR, cz + s0*innerR}
		iR0 := [3]float64{cx + halfW, cy + c0*innerR, cz + s0*innerR}
		iL1 := [3]float64{cx - halfW, cy + c1*innerR, cz + s1*innerR}
		iR1 := [3]float64{cx + halfW, cy + c1*innerR, cz + s1*innerR}

		oL0 := [3]float64{cx - halfW, cy + c0*outerR, cz + s0*outerR}
		oR0 := [3]float64{cx + halfW, cy + c0*outerR, cz + s0*outerR}
		oL1 := [3]float64{cx - halfW, cy + c1*outerR, cz + s1*outerR}
		oR1 := [3]float64{cx + halfW, cy + c1*outerR, cz + s1*outerR}

		// Outer tread
		s.addQuadFlat(oL0, oL1, oR1, oR0)
		// Inner bore
		s.addQuadFlat(iR0, iR1, iL1, iL0)
		// +X side face
		s.addQuadFlat(iR0, oR0, oR1, iR1)
		// -X side face
		s.addQuadFlat(oL0, iL0, iL1, oL1)
	}
}

func mbtrAddTubeSweep(s *mbtrSubmesh, pts [][3]float64, rads []float64, segs int) {
	n := len(pts)
	if n < 2 || len(rads) != n {
		return
	}
	if segs < 5 {
		segs = 5
	}
	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		var tx, ty, tz float64
		if i == 0 {
			tx, ty, tz = pts[1][0]-pts[0][0], pts[1][1]-pts[0][1], pts[1][2]-pts[0][2]
		} else if i == n-1 {
			tx, ty, tz = pts[n-1][0]-pts[n-2][0], pts[n-1][1]-pts[n-2][1], pts[n-1][2]-pts[n-2][2]
		} else {
			tx, ty, tz = pts[i+1][0]-pts[i-1][0], pts[i+1][1]-pts[i-1][1], pts[i+1][2]-pts[i-1][2]
		}
		tx, ty, tz = mbtrNormalize3(tx, ty, tz)
		refX, refY, refZ := 0.0, 1.0, 0.0
		if math.Abs(ty) > 0.9 {
			refX, refY, refZ = 1.0, 0.0, 0.0
		}
		ux, uy, uz := mbtrNormalize3(mbtrCross3(tx, ty, tz, refX, refY, refZ))
		vx, vy, vz := mbtrNormalize3(mbtrCross3(ux, uy, uz, tx, ty, tz))

		r := rads[i]
		vFrac := float64(i) / float64(n-1)
		rings[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			uFrac := float64(j) / float64(segs)
			ang := uFrac * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx := ux*ca + vx*sa
			ny := uy*ca + vy*sa
			nz := uz*ca + vz*sa
			px := pts[i][0] + nx*r
			py := pts[i][1] + ny*r
			pz := pts[i][2] + nz*r
			rings[i][j] = s.addVertex(px, py, pz, nx, ny, nz, uFrac, vFrac)
		}
	}
	for i := 0; i < n-1; i++ {
		for j := 0; j < segs; j++ {
			a := rings[i][j]
			b := rings[i+1][j]
			c := rings[i+1][j+1]
			d := rings[i][j+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
	// Cap tip
	tip := pts[n-1]
	tx, ty, tz := mbtrNormalize3(pts[n-1][0]-pts[n-2][0], pts[n-1][1]-pts[n-2][1], pts[n-1][2]-pts[n-2][2])
	tipIdx := s.addVertex(tip[0], tip[1], tip[2], tx, ty, tz, 0.5, 1.0)
	for j := 0; j < segs; j++ {
		s.addTri(rings[n-1][j], tipIdx, rings[n-1][j+1])
	}
}

// =============================================================================
// Submesh & Primitive Geometry Builders
// =============================================================================

type mbtrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mbtrSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	ux, uy, uz := mbtrNormalize3(nx, ny, nz)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(ux), Y: float32(uy), Z: float32(uz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mbtrSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mbtrSubmesh) addQuadFlat(a, b, c, d [3]float64) {
	e1x, e1y, e1z := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	e2x, e2y, e2z := d[0]-a[0], d[1]-a[1], d[2]-a[2]
	nx, ny, nz := mbtrNormalize3(mbtrCross3(e1x, e1y, e1z, e2x, e2y, e2z))
	uLen := math.Sqrt(e1x*e1x + e1y*e1y + e1z*e1z)
	vLen := math.Sqrt(e2x*e2x + e2y*e2y + e2z*e2z)
	i0 := s.addVertex(a[0], a[1], a[2], nx, ny, nz, 0, 0)
	i1 := s.addVertex(b[0], b[1], b[2], nx, ny, nz, uLen, 0)
	i2 := s.addVertex(c[0], c[1], c[2], nx, ny, nz, uLen, vLen)
	i3 := s.addVertex(d[0], d[1], d[2], nx, ny, nz, 0, vLen)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mbtrSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	v000 := [3]float64{cx - hx, cy - hy, cz - hz}
	v100 := [3]float64{cx + hx, cy - hy, cz - hz}
	v110 := [3]float64{cx + hx, cy + hy, cz - hz}
	v010 := [3]float64{cx - hx, cy + hy, cz - hz}
	v001 := [3]float64{cx - hx, cy - hy, cz + hz}
	v101 := [3]float64{cx + hx, cy - hy, cz + hz}
	v111 := [3]float64{cx + hx, cy + hy, cz + hz}
	v011 := [3]float64{cx - hx, cy + hy, cz + hz}

	s.addQuadFlat(v001, v101, v111, v011)
	s.addQuadFlat(v100, v000, v010, v110)
	s.addQuadFlat(v011, v111, v110, v010)
	s.addQuadFlat(v000, v100, v101, v001)
	s.addQuadFlat(v101, v100, v110, v111)
	s.addQuadFlat(v000, v001, v011, v010)
}

func (s *mbtrSubmesh) addOrientedBox(p0, p1 [3]float64, width, height float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-6 {
		return
	}
	ax, ay, az := dx/dist, dy/dist, dz/dist
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mbtrNormalize3(mbtrCross3(ax, ay, az, refX, refY, refZ))
	vx, vy, vz := mbtrNormalize3(mbtrCross3(ux, uy, uz, ax, ay, az))

	hw, hh := width*0.5, height*0.5
	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return [3]float64{
			base[0] + ux*su*hw + vx*sv*hh,
			base[1] + uy*su*hw + vy*sv*hh,
			base[2] + uz*su*hw + vz*sv*hh,
		}
	}
	a0 := pt(p0, -1, -1)
	a1 := pt(p0, 1, -1)
	a2 := pt(p0, 1, 1)
	a3 := pt(p0, -1, 1)
	b0 := pt(p1, -1, -1)
	b1 := pt(p1, 1, -1)
	b2 := pt(p1, 1, 1)
	b3 := pt(p1, -1, 1)

	// Side faces
	s.addQuadFlat(a0, b0, b1, a1)
	s.addQuadFlat(a1, b1, b2, a2)
	s.addQuadFlat(a2, b2, b3, a3)
	s.addQuadFlat(a3, b3, b0, a0)
	// End caps
	s.addQuadFlat(a0, a1, a2, a3)
	s.addQuadFlat(b1, b0, b3, b2)
}

func (s *mbtrSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-6 {
		return
	}
	if segs < 5 {
		segs = 5
	}
	ax, ay, az := dx/dist, dy/dist, dz/dist
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mbtrNormalize3(mbtrCross3(ax, ay, az, refX, refY, refZ))
	vx, vy, vz := mbtrNormalize3(mbtrCross3(ux, uy, uz, ax, ay, az))

	slope := (r0 - r1) / dist
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uFrac := float64(i) / float64(segs)
		ang := uFrac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		nx, ny, nz := mbtrNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)
		ring0[i] = s.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, nx, ny, nz, uFrac, 0)
		ring1[i] = s.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, nx, ny, nz, uFrac, dist)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring1[i], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring0[i+1])
	}
	if cap0 && r0 > 1e-6 {
		cIdx := s.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = s.addVertex(p0[0]+(ux*ca+vx*sa)*r0, p0[1]+(uy*ca+vy*sa)*r0, p0[2]+(uz*ca+vz*sa)*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := s.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = s.addVertex(p1[0]+(ux*ca+vx*sa)*r1, p1[1]+(uy*ca+vy*sa)*r1, p1[2]+(uz*ca+vz*sa)*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
}

func (s *mbtrSubmesh) addCone(p0, p1 [3]float64, r0 float64, segs int) {
	s.addCylinder(p0, p1, r0, r0*0.03, segs, true, true)
}

func (s *mbtrSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 4 {
		uSegs = 4
	}
	if vSegs < 3 {
		vSegs = 3
	}
	grid := make([][]uint32, vSegs+1)
	for iv := 0; iv <= vSegs; iv++ {
		vFrac := float64(iv) / float64(vSegs)
		phi := vFrac * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[iv] = make([]uint32, uSegs+1)
		for iu := 0; iu <= uSegs; iu++ {
			uFrac := float64(iu) / float64(uSegs)
			theta := uFrac * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			px := cx + nx*rx
			py := cy + ny*ry
			pz := cz + nz*rz
			grid[iv][iu] = s.addVertex(px, py, pz, nx/rx, ny/ry, nz/rz, uFrac, vFrac)
		}
	}
	for iv := 0; iv < vSegs; iv++ {
		for iu := 0; iu < uSegs; iu++ {
			a := grid[iv][iu]
			b := grid[iv+1][iu]
			c := grid[iv+1][iu+1]
			d := grid[iv][iu+1]
			if iv > 0 {
				s.addTri(a, d, b)
			}
			if iv < vSegs-1 {
				s.addTri(b, d, c)
			}
		}
	}
}

func mbtrGroundOnYZero(subs []*mbtrSubmesh) {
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
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y = float32(float64(s.positions[i].Y) - minY)
		}
	}
}

// =============================================================================
// Math, Color, PRNG & Atomic IO Helpers
// =============================================================================

func mbtrCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mbtrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbtrSRGBToLinear(c float64) float64 {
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

func mbtrHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mbtrSRGBToLinear(float64(r) / 255.0),
		mbtrSRGBToLinear(float64(g) / 255.0),
		mbtrSRGBToLinear(float64(b) / 255.0),
	}
}

func mbtrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mbtrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbtrCleanZero(v[0]), mbtrCleanZero(v[1]), mbtrCleanZero(v[2])}
}

type mbtrRNG struct {
	state uint64
}

func mbtrNewRNG(seed int64) *mbtrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbtrRNG{state: s}
}

func (r *mbtrRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbtrRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mbtrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbatteringram-*.tmp")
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
