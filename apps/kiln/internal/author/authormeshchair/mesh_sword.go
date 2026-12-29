package authormeshchair

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mswdDefaultStyle      = "broadsword"
	mswdDefaultBladeSteel = "#d0d6dc"
	mswdDefaultBladeScifi = "#33ddff"
	mswdDefaultGuardColor = "#c4a24c"
	mswdDefaultGripColor  = "#4a2e1e"
)

// MeshSwordOptions configures BuildMeshSword and WriteMeshSwordGLB.
type MeshSwordOptions struct {
	Style      string
	Length     float64
	BladeWidth float64
	BladeColor string
	GuardColor string
	GripColor  string
}

// DefaultMeshSwordOptions returns the default procedural RPG melee weapon options.
func DefaultMeshSwordOptions() MeshSwordOptions {
	return MeshSwordOptions{
		Style:      mswdDefaultStyle,
		Length:     0,
		BladeWidth: 0,
		BladeColor: "",
		GuardColor: mswdDefaultGuardColor,
		GripColor:  mswdDefaultGripColor,
	}
}

// MeshSwordReport summarizes a BuildMeshSword or WriteMeshSwordGLB run.
type MeshSwordReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mswdStyleSpec struct {
	defaultLength     float64
	defaultBladeWidth float64
	gripFrac          float64
	pommelFrac        float64
	guardFrac         float64
}

func mswdLookupStyle(style string) (mswdStyleSpec, bool) {
	switch style {
	case "broadsword":
		return mswdStyleSpec{
			defaultLength:     1.05,
			defaultBladeWidth: 0.056,
			gripFrac:          0.14,
			pommelFrac:        0.05,
			guardFrac:         0.025,
		}, true
	case "katana":
		return mswdStyleSpec{
			defaultLength:     1.10,
			defaultBladeWidth: 0.036,
			gripFrac:          0.22,
			pommelFrac:        0.025,
			guardFrac:         0.012,
		}, true
	case "greatsword":
		return mswdStyleSpec{
			defaultLength:     1.55,
			defaultBladeWidth: 0.082,
			gripFrac:          0.20,
			pommelFrac:        0.06,
			guardFrac:         0.028,
		}, true
	case "dagger":
		return mswdStyleSpec{
			defaultLength:     0.45,
			defaultBladeWidth: 0.036,
			gripFrac:          0.22,
			pommelFrac:        0.08,
			guardFrac:         0.03,
		}, true
	case "scifi":
		return mswdStyleSpec{
			defaultLength:     1.15,
			defaultBladeWidth: 0.042,
			gripFrac:          0.17,
			pommelFrac:        0.045,
			guardFrac:         0.065,
		}, true
	default:
		return mswdStyleSpec{}, false
	}
}

type mswdNormalizedOpts struct {
	style      string
	spec       mswdStyleSpec
	length     float64
	bladeWidth float64
	bladeColor [3]float64
	guardColor [3]float64
	gripColor  [3]float64
}

func mswdNormalizeOptions(opts MeshSwordOptions) (mswdNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mswdDefaultStyle
	}
	spec, ok := mswdLookupStyle(style)
	if !ok {
		return mswdNormalizedOpts{}, fmt.Errorf("gen mesh sword: unsupported style %q (want broadsword, katana, greatsword, dagger, or scifi)", opts.Style)
	}

	if !mswdIsFinite(opts.Length) || opts.Length < 0 {
		return mswdNormalizedOpts{}, fmt.Errorf("gen mesh sword: length must be finite and >= 0, got %v", opts.Length)
	}
	length := opts.Length
	if length == 0 {
		length = spec.defaultLength
	}

	if !mswdIsFinite(opts.BladeWidth) || opts.BladeWidth < 0 {
		return mswdNormalizedOpts{}, fmt.Errorf("gen mesh sword: blade-width must be finite and >= 0, got %v", opts.BladeWidth)
	}
	bladeWidth := opts.BladeWidth
	if bladeWidth == 0 {
		bladeWidth = spec.defaultBladeWidth * (length / spec.defaultLength)
	}

	bladeHex := strings.TrimSpace(opts.BladeColor)
	if bladeHex == "" {
		if style == "scifi" {
			bladeHex = mswdDefaultBladeScifi
		} else {
			bladeHex = mswdDefaultBladeSteel
		}
	}
	bladeColor, err := mswdParseHexRGBLinear(bladeHex)
	if err != nil {
		return mswdNormalizedOpts{}, diag.Usagef("-blade-color: %v", err)
	}

	guardHex := strings.TrimSpace(opts.GuardColor)
	if guardHex == "" {
		guardHex = mswdDefaultGuardColor
	}
	guardColor, err := mswdParseHexRGBLinear(guardHex)
	if err != nil {
		return mswdNormalizedOpts{}, diag.Usagef("-guard-color: %v", err)
	}

	gripHex := strings.TrimSpace(opts.GripColor)
	if gripHex == "" {
		gripHex = mswdDefaultGripColor
	}
	gripColor, err := mswdParseHexRGBLinear(gripHex)
	if err != nil {
		return mswdNormalizedOpts{}, diag.Usagef("-grip-color: %v", err)
	}

	return mswdNormalizedOpts{
		style:      style,
		spec:       spec,
		length:     length,
		bladeWidth: bladeWidth,
		bladeColor: bladeColor,
		guardColor: guardColor,
		gripColor:  gripColor,
	}, nil
}

// BuildMeshSword constructs a deterministic, grip-centered RPG melee weapon
// with separate blade, guard, and grip submeshes.
func BuildMeshSword(opts MeshSwordOptions) (*scenemodel.Built, MeshSwordReport, error) {
	cfg, err := mswdNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSwordReport{}, err
	}

	var bladeB, guardB, gripB mswdBuilder

	switch cfg.style {
	case "broadsword":
		mswdBuildBroadsword(cfg, &bladeB, &guardB, &gripB)
	case "katana":
		mswdBuildKatana(cfg, &bladeB, &guardB, &gripB)
	case "greatsword":
		mswdBuildGreatsword(cfg, &bladeB, &guardB, &gripB)
	case "dagger":
		mswdBuildDagger(cfg, &bladeB, &guardB, &gripB)
	case "scifi":
		mswdBuildScifi(cfg, &bladeB, &guardB, &gripB)
	}

	bladeMat := scenemodel.Material{
		Name: "blade",
		BaseColor: math3d.Vec4{
			X: float32(cfg.bladeColor[0]),
			Y: float32(cfg.bladeColor[1]),
			Z: float32(cfg.bladeColor[2]),
			W: 1.0,
		},
		Metallic:  0.92,
		Roughness: 0.22,
	}
	if cfg.style == "scifi" {
		bladeMat.Metallic = 0.0
		bladeMat.Roughness = 0.15
		bladeMat.Emissive = math3d.Vec3{
			X: float32(cfg.bladeColor[0]),
			Y: float32(cfg.bladeColor[1]),
			Z: float32(cfg.bladeColor[2]),
		}
	}

	guardMat := scenemodel.Material{
		Name: "guard",
		BaseColor: math3d.Vec4{
			X: float32(cfg.guardColor[0]),
			Y: float32(cfg.guardColor[1]),
			Z: float32(cfg.guardColor[2]),
			W: 1.0,
		},
		Metallic:  0.88,
		Roughness: 0.30,
	}

	gripMat := scenemodel.Material{
		Name: "grip",
		BaseColor: math3d.Vec4{
			X: float32(cfg.gripColor[0]),
			Y: float32(cfg.gripColor[1]),
			Z: float32(cfg.gripColor[2]),
			W: 1.0,
		},
		Metallic:  0.05,
		Roughness: 0.82,
	}
	if cfg.style == "scifi" {
		gripMat.Metallic = 0.18
		gripMat.Roughness = 0.70
	}

	submeshes := []struct {
		builder *mswdBuilder
		mat     scenemodel.Material
	}{
		{&bladeB, bladeMat},
		{&guardB, guardMat},
		{&gripB, gripMat},
	}

	parts := make([]scenemodel.Part, 0, len(submeshes))
	totalVerts := 0
	totalTris := 0
	hasBounds := false
	var bMin, bMax [3]float64

	for i, sub := range submeshes {
		mesh := sub.builder.ToMesh()
		for _, p := range mesh.Positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if !hasBounds {
				bMin = [3]float64{x, y, z}
				bMax = bMin
				hasBounds = true
			} else {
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
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     uint32(i),
			MaterialID: uint32(i),
			Material:   sub.mat,
		})
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sword")
	if err := root.AddChild(node); err != nil {
		return nil, MeshSwordReport{}, fmt.Errorf("gen mesh sword: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sword": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sword",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshSwordReport{
		Style:     cfg.style,
		Length:    cfg.length,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mswdCleanVec3(bMin),
		BoundsMax: mswdCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSwordGLB generates a procedural melee weapon and writes it atomically to outPath.
func WriteMeshSwordGLB(outPath string, opts MeshSwordOptions) (MeshSwordReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSwordReport{}, errors.New("gen mesh sword: output path is required")
	}

	built, rep, err := BuildMeshSword(opts)
	if err != nil {
		return MeshSwordReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSwordReport{}, fmt.Errorf("gen mesh sword: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSwordReport{}, fmt.Errorf("gen mesh sword: mkdir: %w", err)
	}
	if err := mswdWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSwordReport{}, fmt.Errorf("gen mesh sword: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// Style builders

func mswdBuildBroadsword(cfg mswdNormalizedOpts, blade, guard, grip *mswdBuilder) {
	L := cfg.length
	w := cfg.bladeWidth
	thick := w * 0.24

	gripLen := L * cfg.spec.gripFrac
	pommelLen := L * cfg.spec.pommelFrac
	guardThick := L * cfg.spec.guardFrac

	yGripBot := -gripLen * 0.5
	yGripTop := gripLen * 0.5
	yPommelBot := yGripBot - pommelLen
	yGuardTop := yGripTop + guardThick
	yTip := yPommelBot + L

	// Grip: leather-wrapped oval cylinder centered at (0, 0, 0).
	gripRx := math.Max(w*0.30, 0.014*L)
	gripRz := math.Max(thick*0.95, 0.011*L)
	mswdAddWrappedGrip(grip, yGripBot, yGripTop, gripRx, gripRz, 12, 7, 0.08)

	// Pommel: faceted wheel/octagonal pommel in guard material.
	pomRx := gripRx * 1.45
	pomRz := gripRz * 1.35
	pomRings := [][][3]float64{
		mswdEllipseRing(0, yPommelBot, 0, pomRx*0.32, pomRz*0.32, 8),
		mswdEllipseRing(0, yPommelBot+pommelLen*0.38, 0, pomRx, pomRz, 8),
		mswdEllipseRing(0, yPommelBot+pommelLen*0.72, 0, pomRx*0.92, pomRz*0.92, 8),
		mswdEllipseRing(0, yGripBot+0.002*L, 0, gripRx*0.95, gripRz*0.95, 8),
	}
	guard.AddLoft(pomRings, true, true)

	// Crossguard: straight bar with flared quillon tips.
	guardHalfSpan := math.Max(0.11*L, w*1.85)
	guardMidY := yGripTop + guardThick*0.5
	guardDepth := math.Max(thick*1.6, gripRz*1.35)
	mswdAddCrossguard(guard, guardHalfSpan, guardMidY, guardThick, guardDepth, 0.0, 1.35)

	// Blade: tapered diamond cross-section double-edged steel blade.
	yBladeBase := yGuardTop - guardThick*0.15
	bladeSpan := yTip - yBladeBase
	stations := []struct {
		t  float64
		ws float64
		ts float64
	}{
		{0.00, 1.00, 1.00},
		{0.25, 0.94, 0.92},
		{0.55, 0.85, 0.80},
		{0.80, 0.72, 0.65},
		{0.92, 0.42, 0.42},
	}
	bladeRings := make([][][3]float64, 0, len(stations))
	for _, st := range stations {
		y := yBladeBase + st.t*bladeSpan
		bladeRings = append(bladeRings, mswdDiamondRing(0, y, 0, w*0.5*st.ws, thick*0.5*st.ts))
	}
	blade.addLoftToApex(bladeRings, [3]float64{0, yTip, 0}, true)
}

func mswdBuildKatana(cfg mswdNormalizedOpts, blade, guard, grip *mswdBuilder) {
	L := cfg.length
	w := cfg.bladeWidth
	thick := w * 0.24

	gripLen := L * cfg.spec.gripFrac
	pommelLen := L * cfg.spec.pommelFrac
	guardThick := L * cfg.spec.guardFrac

	yGripBot := -gripLen * 0.5
	yGripTop := gripLen * 0.5
	yPommelBot := yGripBot - pommelLen
	yGuardTop := yGripTop + guardThick
	yTip := yPommelBot + L

	// Grip: elongated two-handed oval tsuka with ito wrap ribbing.
	gripRx := math.Max(w*0.42, 0.013*L)
	gripRz := math.Max(thick*1.15, 0.0095*L)
	mswdAddWrappedGrip(grip, yGripBot, yGripTop, gripRx, gripRz, 12, 10, 0.07)

	// Kashira cap at bottom of grip (guard material).
	kashiraRings := [][][3]float64{
		mswdEllipseRing(0, yPommelBot, 0, gripRx*0.72, gripRz*0.72, 10),
		mswdEllipseRing(0, yPommelBot+pommelLen*0.35, 0, gripRx*1.06, gripRz*1.06, 10),
		mswdEllipseRing(0, yGripBot+0.002*L, 0, gripRx*1.02, gripRz*1.02, 10),
	}
	guard.AddLoft(kashiraRings, true, true)

	// Disc tsuba guard + habaki blade collar.
	tsubaRx := math.Max(0.038*L, w*1.05)
	tsubaRz := tsubaRx * 0.88
	tsubaRings := [][][3]float64{
		mswdEllipseRing(0, yGripTop, 0, tsubaRx*0.92, tsubaRz*0.92, 16),
		mswdEllipseRing(0, yGripTop+guardThick*0.25, 0, tsubaRx, tsubaRz, 16),
		mswdEllipseRing(0, yGripTop+guardThick*0.75, 0, tsubaRx, tsubaRz, 16),
		mswdEllipseRing(0, yGuardTop, 0, tsubaRx*0.92, tsubaRz*0.92, 16),
	}
	guard.AddLoft(tsubaRings, true, true)

	habakiLen := 0.022 * L
	habakiRings := [][][3]float64{
		mswdKatanaRing(0, yGuardTop-guardThick*0.1, w*0.56, thick*0.66),
		mswdKatanaRing(0, yGuardTop+habakiLen, w*0.52, thick*0.58),
	}
	guard.AddLoft(habakiRings, true, true)

	// Blade: subtly curved single-edged triangular-section blade (edge on +X, flat spine on -X, curve toward -X).
	yBladeBase := yGuardTop + habakiLen*0.6
	bladeSpan := yTip - yBladeBase
	curveAmt := 0.028 * L
	steps := 12
	bladeRings := make([][][3]float64, 0, steps)
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps)
		y := yBladeBase + t*bladeSpan
		cx := -curveAmt * t * t
		ws := 1.0 - 0.16*t
		ts := 1.0 - 0.25*t
		if t > 0.85 {
			k := (t - 0.85) / 0.15
			ws *= (1.0 - 0.55*k)
			ts *= (1.0 - 0.50*k)
		}
		bladeRings = append(bladeRings, mswdKatanaRing(cx, y, w*0.5*ws, thick*0.5*ts))
	}
	tipX := -curveAmt
	blade.addLoftToApex(bladeRings, [3]float64{tipX, yTip, 0}, true)
}

func mswdBuildGreatsword(cfg mswdNormalizedOpts, blade, guard, grip *mswdBuilder) {
	L := cfg.length
	w := cfg.bladeWidth
	thick := w * 0.22

	gripLen := L * cfg.spec.gripFrac
	pommelLen := L * cfg.spec.pommelFrac
	guardThick := L * cfg.spec.guardFrac

	yGripBot := -gripLen * 0.5
	yGripTop := gripLen * 0.5
	yPommelBot := yGripBot - pommelLen
	yGuardTop := yGripTop + guardThick
	yTip := yPommelBot + L

	// Grip: long two-handed wrapped oval grip with central riser ring.
	gripRx := math.Max(w*0.26, 0.013*L)
	gripRz := math.Max(thick*0.95, 0.010*L)
	mswdAddWrappedGrip(grip, yGripBot, yGripTop, gripRx, gripRz, 12, 10, 0.09)

	// Spiked pommel ending cleanly at yPommelBot.
	pomRx := gripRx * 1.65
	pomRz := gripRz * 1.50
	pomRings := [][][3]float64{
		mswdEllipseRing(0, yPommelBot+pommelLen*0.32, 0, pomRx*0.55, pomRz*0.55, 8),
		mswdEllipseRing(0, yPommelBot+pommelLen*0.62, 0, pomRx, pomRz, 8),
		mswdEllipseRing(0, yGripBot+0.002*L, 0, gripRx*1.05, gripRz*1.05, 8),
	}
	// Bottom spike from yPommelBot+pommelLen*0.32 down to yPommelBot.
	guard.addLoftFromApex([3]float64{0, yPommelBot, 0}, pomRings, true)

	// Wide swept claymore crossguard with flared upturned quillons.
	guardHalfSpan := math.Max(0.145*L, w*2.45)
	guardMidY := yGripTop + guardThick*0.5
	guardDepth := math.Max(thick*1.85, gripRz*1.45)
	mswdAddCrossguard(guard, guardHalfSpan, guardMidY, guardThick, guardDepth, 0.032*L, 1.55)

	// Blade: narrower ricasso at base flaring into a broad heavy claymore diamond blade.
	yBladeBase := yGuardTop - guardThick*0.15
	bladeSpan := yTip - yBladeBase
	stations := []struct {
		t  float64
		ws float64
		ts float64
	}{
		{0.00, 0.78, 1.05},
		{0.11, 0.76, 1.00},
		{0.14, 1.00, 0.96},
		{0.42, 0.96, 0.88},
		{0.70, 0.86, 0.76},
		{0.86, 0.68, 0.58},
		{0.94, 0.36, 0.36},
	}
	bladeRings := make([][][3]float64, 0, len(stations))
	for _, st := range stations {
		y := yBladeBase + st.t*bladeSpan
		bladeRings = append(bladeRings, mswdDiamondRing(0, y, 0, w*0.5*st.ws, thick*0.5*st.ts))
	}
	blade.addLoftToApex(bladeRings, [3]float64{0, yTip, 0}, true)
}

func mswdBuildDagger(cfg mswdNormalizedOpts, blade, guard, grip *mswdBuilder) {
	L := cfg.length
	w := cfg.bladeWidth
	thick := w * 0.28

	gripLen := L * cfg.spec.gripFrac
	pommelLen := L * cfg.spec.pommelFrac
	guardThick := L * cfg.spec.guardFrac

	yGripBot := -gripLen * 0.5
	yGripTop := gripLen * 0.5
	yPommelBot := yGripBot - pommelLen
	yGuardTop := yGripTop + guardThick
	yTip := yPommelBot + L

	// Grip: compact contoured oval grip.
	gripRx := math.Max(w*0.36, 0.024*L)
	gripRz := math.Max(thick*1.05, 0.019*L)
	mswdAddWrappedGrip(grip, yGripBot, yGripTop, gripRx, gripRz, 12, 6, 0.07)

	// Teardrop pommel tapering smoothly to yPommelBot.
	pomRx := gripRx * 1.30
	pomRz := gripRz * 1.25
	pomRings := [][][3]float64{
		mswdEllipseRing(0, yPommelBot+pommelLen*0.28, 0, pomRx*0.72, pomRz*0.72, 10),
		mswdEllipseRing(0, yPommelBot+pommelLen*0.58, 0, pomRx, pomRz, 10),
		mswdEllipseRing(0, yGripBot+0.004*L, 0, gripRx*0.92, gripRz*0.92, 10),
	}
	guard.addLoftFromApex([3]float64{0, yPommelBot, 0}, pomRings, true)

	// Short upturned guard.
	guardHalfSpan := math.Max(0.11*L, w*1.45)
	guardMidY := yGripTop + guardThick*0.5
	guardDepth := math.Max(thick*1.65, gripRz*1.30)
	mswdAddCrossguard(guard, guardHalfSpan, guardMidY, guardThick, guardDepth, 0.022*L, 1.25)

	// Compact stiletto/dirk double-edged diamond blade with sharp taper.
	yBladeBase := yGuardTop - guardThick*0.15
	bladeSpan := yTip - yBladeBase
	stations := []struct {
		t  float64
		ws float64
		ts float64
	}{
		{0.00, 1.00, 1.00},
		{0.25, 0.84, 0.86},
		{0.55, 0.62, 0.66},
		{0.80, 0.36, 0.42},
		{0.92, 0.16, 0.22},
	}
	bladeRings := make([][][3]float64, 0, len(stations))
	for _, st := range stations {
		y := yBladeBase + st.t*bladeSpan
		bladeRings = append(bladeRings, mswdDiamondRing(0, y, 0, w*0.5*st.ws, thick*0.5*st.ts))
	}
	blade.addLoftToApex(bladeRings, [3]float64{0, yTip, 0}, true)
}

func mswdBuildScifi(cfg mswdNormalizedOpts, blade, guard, grip *mswdBuilder) {
	L := cfg.length
	w := cfg.bladeWidth
	thick := w * 0.42

	gripLen := L * cfg.spec.gripFrac
	pommelLen := L * cfg.spec.pommelFrac
	guardThick := L * cfg.spec.guardFrac

	yGripBot := -gripLen * 0.5
	yGripTop := gripLen * 0.5
	yPommelBot := yGripBot - pommelLen
	yGuardTop := yGripTop + guardThick
	yTip := yPommelBot + L

	// Grip: machined octagonal tech hilt with grip rings centered at (0, 0, 0).
	gripR := math.Max(w*0.42, 0.016*L)
	mswdAddWrappedGrip(grip, yGripBot, yGripTop, gripR, gripR, 8, 8, 0.10)

	// Metallic pommel emitter base cap.
	pomRings := [][][3]float64{
		mswdEllipseRing(0, yPommelBot, 0, gripR*0.85, gripR*0.85, 8),
		mswdEllipseRing(0, yPommelBot+pommelLen*0.35, 0, gripR*1.25, gripR*1.25, 8),
		mswdEllipseRing(0, yGripBot+0.002*L, 0, gripR*1.12, gripR*1.12, 8),
	}
	guard.AddLoft(pomRings, true, true)

	// Angular metallic emitter shroud + twin energy emitter fins.
	shroudRings := [][][3]float64{
		mswdEllipseRing(0, yGripTop, 0, gripR*1.15, gripR*1.15, 8),
		mswdEllipseRing(0, yGripTop+guardThick*0.45, 0, gripR*1.55, gripR*1.30, 8),
		mswdEllipseRing(0, yGuardTop, 0, gripR*1.28, gripR*1.08, 8),
	}
	guard.AddLoft(shroudRings, true, true)

	// Twin angular side emitter prongs framing the base of the plasma beam.
	prongH := guardThick * 0.85
	prongW := gripR * 0.48
	prongD := gripR * 0.80
	prongOffsetX := gripR * 1.42
	prongY := yGuardTop + prongH*0.25
	guard.AddBox(-prongOffsetX, prongY, 0, prongW, prongH, prongD)
	guard.AddBox(prongOffsetX, prongY, 0, prongW, prongH, prongD)

	// Glowing plasma/energy blade: faceted hexagonal beam tapering to an energy point.
	yBladeBase := yGuardTop - guardThick*0.15
	bladeSpan := yTip - yBladeBase
	stations := []struct {
		t  float64
		ws float64
		ts float64
	}{
		{0.00, 0.92, 0.92},
		{0.08, 1.00, 1.00},
		{0.78, 0.92, 0.92},
		{0.92, 0.65, 0.65},
	}
	bladeRings := make([][][3]float64, 0, len(stations))
	for _, st := range stations {
		y := yBladeBase + st.t*bladeSpan
		bladeRings = append(bladeRings, mswdHexBladeRing(0, y, 0, w*0.5*st.ws, thick*0.5*st.ts))
	}
	blade.addLoftToApex(bladeRings, [3]float64{0, yTip, 0}, true)
}

// Geometry helpers

func mswdAddWrappedGrip(b *mswdBuilder, yBot, yTop, rx, rz float64, radialSegs, wraps int, ribAmp float64) {
	ringsCount := wraps*2 + 1
	rings := make([][][3]float64, 0, ringsCount)
	for i := 0; i < ringsCount; i++ {
		t := float64(i) / float64(ringsCount-1)
		y := yBot + t*(yTop-yBot)
		// Slight ergonomic palm swell in the middle plus wrap ribbing.
		swell := 1.0 + 0.08*math.Sin(t*math.Pi)
		rib := 1.0
		if i > 0 && i < ringsCount-1 && i%2 == 1 {
			rib = 1.0 - ribAmp
		}
		rings = append(rings, mswdEllipseRing(0, y, 0, rx*swell*rib, rz*swell*rib, radialSegs))
	}
	b.AddLoft(rings, true, true)
}

// mswdAddCrossguard builds a symmetric crossguard spanning [-halfSpan, +halfSpan]
// along X, optionally sweeping upward by tipLiftY and flaring tips by tipFlare.
func mswdAddCrossguard(b *mswdBuilder, halfSpan, midY, height, depth, tipLiftY, tipFlare float64) {
	stations := []struct {
		u  float64 // -1..+1 along X
		hs float64
		ds float64
	}{
		{-1.00, tipFlare, tipFlare * 0.90},
		{-0.82, 0.88, 0.85},
		{-0.25, 1.00, 1.00},
		{0.00, 1.12, 1.10},
		{0.25, 1.00, 1.00},
		{0.82, 0.88, 0.85},
		{1.00, tipFlare, tipFlare * 0.90},
	}

	// Build as a loft along local +Y then rotate +Y -> +X via (lx, ly, lz) -> (ly, -lx, lz)
	// which has determinant +1 and preserves CCW outward normals.
	rings := make([][][3]float64, 0, len(stations))
	for _, st := range stations {
		x := st.u * halfSpan
		au := math.Abs(st.u)
		yOff := midY + tipLiftY*au*au
		hy := height * 0.5 * st.hs
		hz := depth * 0.5 * st.ds
		// Local ring around +Y (CCW viewed from +Y -> becomes CCW viewed from +X after rotation).
		// Wait: transform (lx, ly, lz) -> (x=ly, y=yOff-lx, z=lz).
		local := mswdChamferRectRing(hy, hz)
		world := make([][3]float64, len(local))
		for k, p := range local {
			world[k] = [3]float64{x, yOff - p[0], p[2]}
		}
		rings = append(rings, world)
	}
	b.AddLoft(rings, true, true)
}

// mswdEllipseRing returns n points in CCW order when viewed from +Y.
func mswdEllipseRing(cx, y, cz, rx, rz float64, n int) [][3]float64 {
	ring := make([][3]float64, n)
	for i := 0; i < n; i++ {
		ang := (2.0 * math.Pi * float64(i)) / float64(n)
		ring[i] = [3]float64{
			cx + rx*math.Cos(ang),
			y,
			cz - rz*math.Sin(ang),
		}
	}
	return ring
}

// mswdDiamondRing returns a 4-vertex double-edged diamond cross-section in CCW order from +Y.
func mswdDiamondRing(cx, y, cz, halfW, halfT float64) [][3]float64 {
	return [][3]float64{
		{cx + halfW, y, cz},
		{cx, y, cz - halfT},
		{cx - halfW, y, cz},
		{cx, y, cz + halfT},
	}
}

// mswdKatanaRing returns a 3-vertex single-edged triangular cross-section in CCW order from +Y:
// sharp cutting edge at +X, flat spine (mune) at -X.
func mswdKatanaRing(cx, y, halfW, halfT float64) [][3]float64 {
	return [][3]float64{
		{cx + halfW, y, 0},
		{cx - halfW, y, -halfT},
		{cx - halfW, y, halfT},
	}
}

// mswdHexBladeRing returns a 6-vertex flattened hexagonal cross-section in CCW order from +Y.
func mswdHexBladeRing(cx, y, cz, halfW, halfT float64) [][3]float64 {
	return [][3]float64{
		{cx + halfW, y, cz},
		{cx + halfW*0.48, y, cz - halfT},
		{cx - halfW*0.48, y, cz - halfT},
		{cx - halfW, y, cz},
		{cx - halfW*0.48, y, cz + halfT},
		{cx + halfW*0.48, y, cz + halfT},
	}
}

// mswdChamferRectRing returns an 8-vertex chamfered rectangle in the XZ plane (CCW from +Y).
func mswdChamferRectRing(hx, hz float64) [][3]float64 {
	cx := hx * 0.76
	cz := hz * 0.76
	return [][3]float64{
		{hx, 0, cz},
		{hx, 0, -cz},
		{cx, 0, -hz},
		{-cx, 0, -hz},
		{-hx, 0, -cz},
		{-hx, 0, cz},
		{-cx, 0, hz},
		{cx, 0, hz},
	}
}

// Mesh builder with flat/faceted outward normals and clean UVs.

type mswdBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mswdBuilder) AddTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := mswdSub(p1, p0)
	e2 := mswdSub(p2, p0)
	n := mswdCross(e1, e2)
	nl := mswdLen(n)
	if nl < 1e-12 {
		return
	}
	n = [3]float64{n[0] / nl, n[1] / nl, n[2] / nl}
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}

	base := uint32(len(b.positions))
	b.positions = append(b.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	b.normals = append(b.normals, nv, nv, nv)
	b.uvs = append(b.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mswdBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	b.AddTri(p0, p1, p2, uv0, uv1, uv2)
	b.AddTri(p0, p2, p3, uv0, uv2, uv3)
}

func (b *mswdBuilder) AddLoft(rings [][][3]float64, capBottom, capTop bool) {
	if len(rings) < 2 {
		return
	}
	n := len(rings[0])
	if n < 3 {
		return
	}
	for i := 0; i < len(rings)-1; i++ {
		v0 := float64(i) / float64(len(rings)-1)
		v1 := float64(i+1) / float64(len(rings)-1)
		r0 := rings[i]
		r1 := rings[i+1]
		for j := 0; j < n; j++ {
			jn := (j + 1) % n
			u0 := float64(j) / float64(n)
			u1 := float64(j+1) / float64(n)
			b.AddQuad(r0[j], r0[jn], r1[jn], r1[j],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
	if capBottom {
		b.addCap(rings[0], true)
	}
	if capTop {
		b.addCap(rings[len(rings)-1], false)
	}
}

func (b *mswdBuilder) addLoftToApex(rings [][][3]float64, apex [3]float64, capBottom bool) {
	if len(rings) == 0 {
		return
	}
	if len(rings) >= 2 {
		b.AddLoft(rings, capBottom, false)
	} else if capBottom {
		b.addCap(rings[0], true)
	}
	last := rings[len(rings)-1]
	n := len(last)
	for j := 0; j < n; j++ {
		jn := (j + 1) % n
		u0 := float64(j) / float64(n)
		u1 := float64(j+1) / float64(n)
		um := 0.5 * (u0 + u1)
		b.AddTri(last[j], last[jn], apex, [2]float64{u0, 0.9}, [2]float64{u1, 0.9}, [2]float64{um, 1.0})
	}
}

func (b *mswdBuilder) addLoftFromApex(apex [3]float64, rings [][][3]float64, capTop bool) {
	if len(rings) == 0 {
		return
	}
	first := rings[0]
	n := len(first)
	for j := 0; j < n; j++ {
		jn := (j + 1) % n
		u0 := float64(j) / float64(n)
		u1 := float64(j+1) / float64(n)
		um := 0.5 * (u0 + u1)
		b.AddTri(apex, first[jn], first[j], [2]float64{um, 0.0}, [2]float64{u1, 0.1}, [2]float64{u0, 0.1})
	}
	if len(rings) >= 2 {
		b.AddLoft(rings, false, capTop)
	} else if capTop {
		b.addCap(first, false)
	}
}

func (b *mswdBuilder) addCap(ring [][3]float64, flip bool) {
	n := len(ring)
	if n < 3 {
		return
	}
	var c [3]float64
	for _, p := range ring {
		c[0] += p[0]
		c[1] += p[1]
		c[2] += p[2]
	}
	inv := 1.0 / float64(n)
	c[0] *= inv
	c[1] *= inv
	c[2] *= inv

	for j := 0; j < n; j++ {
		jn := (j + 1) % n
		a0 := (2.0 * math.Pi * float64(j)) / float64(n)
		a1 := (2.0 * math.Pi * float64(jn)) / float64(n)
		uvC := [2]float64{0.5, 0.5}
		uv0 := [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)}
		uv1 := [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)}
		if flip {
			b.AddTri(c, ring[jn], ring[j], uvC, uv1, uv0)
		} else {
			b.AddTri(c, ring[j], ring[jn], uvC, uv0, uv1)
		}
	}
}

func (b *mswdBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	u00, u10, u11, u01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	// +Z
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, u00, u10, u11, u01)
	// -Z
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, u00, u10, u11, u01)
	// +X
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, u00, u10, u11, u01)
	// -X
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, u00, u10, u11, u01)
	// +Y
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, u00, u10, u11, u01)
	// -Y
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, u00, u10, u11, u01)
}

func (b *mswdBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   b.indices,
	})
}

// Math and color helpers

func mswdSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mswdCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mswdLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mswdIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mswdCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mswdCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mswdCleanZero(v[0]), mswdCleanZero(v[1]), mswdCleanZero(v[2])}
}

func mswdParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mswdSRGBToLinear(float64(r) / 255.0),
		mswdSRGBToLinear(float64(g) / 255.0),
		mswdSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mswdSRGBToLinear(c float64) float64 {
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

func mswdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsword-*.tmp")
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
