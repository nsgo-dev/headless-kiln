package authormeshrocket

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
	mradDefaultPreset   = "cathedral"
	mradDefaultDialGlow = 1.0
	mradDefaultSegments = 20
	mradDefaultSeed     = int64(1)

	mradMinSegments = 8
	mradMaxSegments = 64
	mradMinKnobs    = 1
	mradMaxKnobs    = 12
	mradMaxDialGlow = 4.0
)

// MeshRadioOptions configures BuildMeshRadio and WriteMeshRadioGLB.
type MeshRadioOptions struct {
	Preset        string
	Width         float64
	Depth         float64
	Height        float64
	AntennaLength float64
	Knobs         int
	DialGlow      float64
	Segments      int
	Seed          int64
	BodyColor     string
	GrilleColor   string
	ChromeColor   string
	DialColor     string
	AccentColor   string
}

// DefaultMeshRadioOptions returns the default procedural radio generator options.
func DefaultMeshRadioOptions() MeshRadioOptions {
	return MeshRadioOptions{
		Preset:        mradDefaultPreset,
		Width:         0,
		Depth:         0,
		Height:        0,
		AntennaLength: 0,
		Knobs:         0,
		DialGlow:      mradDefaultDialGlow,
		Segments:      mradDefaultSegments,
		Seed:          mradDefaultSeed,
	}
}

// MeshRadioReport summarizes a BuildMeshRadio or WriteMeshRadioGLB run.
type MeshRadioReport struct {
	Output        string     `json:"output,omitempty"`
	Preset        string     `json:"preset"`
	Width         float64    `json:"width"`
	Depth         float64    `json:"depth"`
	Height        float64    `json:"height"`
	AntennaLength float64    `json:"antennaLength"`
	Knobs         int        `json:"knobs"`
	DialGlow      float64    `json:"dialGlow"`
	Segments      int        `json:"segments"`
	Seed          int64      `json:"seed"`
	Vertices      int        `json:"vertices"`
	Triangles     int        `json:"triangles"`
	Submeshes     int        `json:"submeshes"`
	Materials     []string   `json:"materials"`
	BoundsMin     [3]float64 `json:"boundsMin"`
	BoundsMax     [3]float64 `json:"boundsMax"`
}

type mradPresetSpec struct {
	width         float64
	depth         float64
	height        float64
	antennaLength float64
	knobs         int
	bodyHex       string
	grilleHex     string
	chromeHex     string
	dialHex       string
	accentHex     string
	bodyRough     float32
	bodyMetal     float32
	grilleRough   float32
	grilleMetal   float32
	chromeRough   float32
	chromeMetal   float32
	dialRough     float32
	accentRough   float32
	accentMetal   float32
}

var mradPresets = map[string]mradPresetSpec{
	"cathedral": {
		width:         0.34,
		depth:         0.22,
		height:        0.42,
		antennaLength: 0.0,
		knobs:         3,
		bodyHex:       "#5a3319",
		grilleHex:     "#8f7349",
		chromeHex:     "#b89348",
		dialHex:       "#ffb240",
		accentHex:     "#261a14",
		bodyRough:     0.42,
		bodyMetal:     0.02,
		grilleRough:   0.90,
		grilleMetal:   0.00,
		chromeRough:   0.30,
		chromeMetal:   0.85,
		dialRough:     0.22,
		accentRough:   0.30,
		accentMetal:   0.05,
	},
	"boombox": {
		width:         0.58,
		depth:         0.17,
		height:        0.30,
		antennaLength: 0.48,
		knobs:         4,
		bodyHex:       "#23262c",
		grilleHex:     "#16181c",
		chromeHex:     "#d6dce2",
		dialHex:       "#54f08a",
		accentHex:     "#c82c28",
		bodyRough:     0.50,
		bodyMetal:     0.12,
		grilleRough:   0.72,
		grilleMetal:   0.30,
		chromeRough:   0.16,
		chromeMetal:   0.94,
		dialRough:     0.20,
		accentRough:   0.38,
		accentMetal:   0.18,
	},
	"military": {
		width:         0.28,
		depth:         0.14,
		height:        0.34,
		antennaLength: 0.68,
		knobs:         4,
		bodyHex:       "#475237",
		grilleHex:     "#2b3025",
		chromeHex:     "#7b8278",
		dialHex:       "#78e864",
		accentHex:     "#1f221d",
		bodyRough:     0.74,
		bodyMetal:     0.25,
		grilleRough:   0.82,
		grilleMetal:   0.15,
		chromeRough:   0.42,
		chromeMetal:   0.78,
		dialRough:     0.25,
		accentRough:   0.62,
		accentMetal:   0.08,
	},
	"bakelite": {
		width:         0.30,
		depth:         0.16,
		height:        0.20,
		antennaLength: 0.0,
		knobs:         2,
		bodyHex:       "#9bd4c4",
		grilleHex:     "#e8dfc8",
		chromeHex:     "#dde2e8",
		dialHex:       "#ffd278",
		accentHex:     "#f2ead6",
		bodyRough:     0.24,
		bodyMetal:     0.02,
		grilleRough:   0.86,
		grilleMetal:   0.00,
		chromeRough:   0.14,
		chromeMetal:   0.95,
		dialRough:     0.20,
		accentRough:   0.26,
		accentMetal:   0.02,
	},
	"ham": {
		width:         0.42,
		depth:         0.28,
		height:        0.20,
		antennaLength: 0.38,
		knobs:         6,
		bodyHex:       "#3a414a",
		grilleHex:     "#1e2228",
		chromeHex:     "#c8d0d8",
		dialHex:       "#ffa834",
		accentHex:     "#1b1e23",
		bodyRough:     0.44,
		bodyMetal:     0.68,
		grilleRough:   0.65,
		grilleMetal:   0.42,
		chromeRough:   0.20,
		chromeMetal:   0.92,
		dialRough:     0.22,
		accentRough:   0.46,
		accentMetal:   0.22,
	},
}

type mradNormalizedOpts struct {
	preset        string
	spec          mradPresetSpec
	width         float64
	depth         float64
	height        float64
	antennaLength float64
	knobs         int
	dialGlow      float64
	segments      int
	seed          int64
	bodyColor     [3]float64
	grilleColor   [3]float64
	chromeColor   [3]float64
	dialColor     [3]float64
	accentColor   [3]float64
}

func mradNormalizeOptions(opts MeshRadioOptions) (mradNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mradDefaultPreset
	}
	spec, ok := mradPresets[preset]
	if !ok {
		return mradNormalizedOpts{}, fmt.Errorf("gen mesh radio: unsupported preset %q (want cathedral, boombox, military, bakelite, or ham)", opts.Preset)
	}

	if !mradIsFinite(opts.Width) || opts.Width < 0 {
		return mradNormalizedOpts{}, fmt.Errorf("gen mesh radio: width must be finite and >= 0, got %v", opts.Width)
	}
	if !mradIsFinite(opts.Depth) || opts.Depth < 0 {
		return mradNormalizedOpts{}, fmt.Errorf("gen mesh radio: depth must be finite and >= 0, got %v", opts.Depth)
	}
	if !mradIsFinite(opts.Height) || opts.Height < 0 {
		return mradNormalizedOpts{}, fmt.Errorf("gen mesh radio: height must be finite and >= 0, got %v", opts.Height)
	}
	if !mradIsFinite(opts.AntennaLength) || opts.AntennaLength < 0 {
		return mradNormalizedOpts{}, fmt.Errorf("gen mesh radio: antenna-length must be finite and >= 0, got %v", opts.AntennaLength)
	}
	if !mradIsFinite(opts.DialGlow) || opts.DialGlow < 0 || opts.DialGlow > mradMaxDialGlow {
		return mradNormalizedOpts{}, fmt.Errorf("gen mesh radio: dial-glow must be in [0, %.1f], got %v", mradMaxDialGlow, opts.DialGlow)
	}
	if opts.Knobs < 0 || opts.Knobs > mradMaxKnobs {
		return mradNormalizedOpts{}, fmt.Errorf("gen mesh radio: knobs must be 0 or in [%d, %d], got %d", mradMinKnobs, mradMaxKnobs, opts.Knobs)
	}
	segments := opts.Segments
	if segments == 0 {
		segments = mradDefaultSegments
	}
	if segments < mradMinSegments || segments > mradMaxSegments {
		return mradNormalizedOpts{}, fmt.Errorf("gen mesh radio: segments must be in [%d, %d], got %d", mradMinSegments, mradMaxSegments, opts.Segments)
	}

	w := opts.Width
	if w == 0 {
		w = spec.width
	}
	d := opts.Depth
	if d == 0 {
		d = spec.depth
	}
	h := opts.Height
	if h == 0 {
		h = spec.height
	}
	ant := opts.AntennaLength
	if ant == 0 {
		ant = spec.antennaLength
	}
	knobs := opts.Knobs
	if knobs == 0 {
		knobs = spec.knobs
	}

	bodyColor, err := mradResolveHex(opts.BodyColor, spec.bodyHex, "body-color")
	if err != nil {
		return mradNormalizedOpts{}, err
	}
	grilleColor, err := mradResolveHex(opts.GrilleColor, spec.grilleHex, "grille-color")
	if err != nil {
		return mradNormalizedOpts{}, err
	}
	chromeColor, err := mradResolveHex(opts.ChromeColor, spec.chromeHex, "chrome-color")
	if err != nil {
		return mradNormalizedOpts{}, err
	}
	dialColor, err := mradResolveHex(opts.DialColor, spec.dialHex, "dial-color")
	if err != nil {
		return mradNormalizedOpts{}, err
	}
	accentColor, err := mradResolveHex(opts.AccentColor, spec.accentHex, "accent-color")
	if err != nil {
		return mradNormalizedOpts{}, err
	}

	return mradNormalizedOpts{
		preset:        preset,
		spec:          spec,
		width:         w,
		depth:         d,
		height:        h,
		antennaLength: ant,
		knobs:         knobs,
		dialGlow:      opts.DialGlow,
		segments:      segments,
		seed:          opts.Seed,
		bodyColor:     bodyColor,
		grilleColor:   grilleColor,
		chromeColor:   chromeColor,
		dialColor:     dialColor,
		accentColor:   accentColor,
	}, nil
}

func mradResolveHex(override, fallback, label string) ([3]float64, error) {
	raw := strings.TrimSpace(override)
	if raw == "" {
		raw = fallback
	}
	rgb, err := mradParseHexRGBLinear(raw)
	if err != nil {
		return [3]float64{}, diag.Usagef("-%s: %v", label, err)
	}
	return rgb, nil
}

type mradBuckets struct {
	body   *mradSubmesh
	grille *mradSubmesh
	chrome *mradSubmesh
	dial   *mradSubmesh
	accent *mradSubmesh
}

// BuildMeshRadio constructs a deterministic procedural radio prop model.
func BuildMeshRadio(opts MeshRadioOptions) (*scenemodel.Built, MeshRadioReport, error) {
	cfg, err := mradNormalizeOptions(opts)
	if err != nil {
		return nil, MeshRadioReport{}, err
	}

	b := mradBuckets{
		body:   &mradSubmesh{},
		grille: &mradSubmesh{},
		chrome: &mradSubmesh{},
		dial:   &mradSubmesh{},
		accent: &mradSubmesh{},
	}
	rng := mradNewRNG(cfg.seed)

	switch cfg.preset {
	case "cathedral":
		mradBuildCathedral(cfg, rng, &b)
	case "boombox":
		mradBuildBoombox(cfg, rng, &b)
	case "military":
		mradBuildMilitary(cfg, rng, &b)
	case "bakelite":
		mradBuildBakelite(cfg, rng, &b)
	case "ham":
		mradBuildHam(cfg, rng, &b)
	}

	// Ground all geometry so the lowest point sits at Y = 0.
	mradGroundBuckets(&b)

	dialEmissive := math3d.Vec3{}
	if cfg.dialGlow > 0 {
		scale := float32(cfg.dialGlow * 1.35)
		dialEmissive = math3d.Vec3{
			X: float32(cfg.dialColor[0]) * scale,
			Y: float32(cfg.dialColor[1]) * scale,
			Z: float32(cfg.dialColor[2]) * scale,
		}
	}

	entries := []struct {
		sub *mradSubmesh
		mat scenemodel.Material
	}{
		{
			sub: b.body,
			mat: scenemodel.Material{
				Name:      "radio_body",
				BaseColor: mradVec4(cfg.bodyColor),
				Roughness: cfg.spec.bodyRough,
				Metallic:  cfg.spec.bodyMetal,
			},
		},
		{
			sub: b.grille,
			mat: scenemodel.Material{
				Name:      "radio_grille",
				BaseColor: mradVec4(cfg.grilleColor),
				Roughness: cfg.spec.grilleRough,
				Metallic:  cfg.spec.grilleMetal,
			},
		},
		{
			sub: b.chrome,
			mat: scenemodel.Material{
				Name:      "radio_chrome",
				BaseColor: mradVec4(cfg.chromeColor),
				Roughness: cfg.spec.chromeRough,
				Metallic:  cfg.spec.chromeMetal,
			},
		},
		{
			sub: b.dial,
			mat: scenemodel.Material{
				Name:      "radio_dial",
				BaseColor: mradVec4(cfg.dialColor),
				Roughness: cfg.spec.dialRough,
				Metallic:  0.0,
				Emissive:  dialEmissive,
			},
		},
		{
			sub: b.accent,
			mat: scenemodel.Material{
				Name:      "radio_accent",
				BaseColor: mradVec4(cfg.accentColor),
				Roughness: cfg.spec.accentRough,
				Metallic:  cfg.spec.accentMetal,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("radio")
	if err := root.AddChild(node); err != nil {
		return nil, MeshRadioReport{}, fmt.Errorf("gen mesh radio: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"radio": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "radio",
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

	rep := MeshRadioReport{
		Preset:        cfg.preset,
		Width:         cfg.width,
		Depth:         cfg.depth,
		Height:        cfg.height,
		AntennaLength: cfg.antennaLength,
		Knobs:         cfg.knobs,
		DialGlow:      cfg.dialGlow,
		Segments:      cfg.segments,
		Seed:          cfg.seed,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Submeshes:     len(parts),
		Materials:     matNames,
		BoundsMin:     mradCleanVec3(bMin),
		BoundsMax:     mradCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshRadioGLB generates a procedural radio prop and writes it atomically to outPath.
func WriteMeshRadioGLB(outPath string, opts MeshRadioOptions) (MeshRadioReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshRadioReport{}, errors.New("gen mesh radio: output path is required")
	}

	built, rep, err := BuildMeshRadio(opts)
	if err != nil {
		return MeshRadioReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshRadioReport{}, fmt.Errorf("gen mesh radio: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRadioReport{}, fmt.Errorf("gen mesh radio: mkdir: %w", err)
	}
	if err := mradWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshRadioReport{}, fmt.Errorf("gen mesh radio: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Preset Builders
// ============================================================================

// mradBuildCathedral builds a 1930s arched walnut cathedral tabletop vacuum-tube radio.
func mradBuildCathedral(cfg mradNormalizedOpts, rng *mradRNG, b *mradBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	seg := cfg.segments

	// 1. Corner rubber/wood feet + stepped walnut plinth base.
	footH := h * 0.024
	footR := math.Min(w, d) * 0.055
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.accent.AddCylinderY(sx*(w*0.42), 0, sz*(d*0.38), footR, footR*0.85, footH, max(8, seg/2))
		}
	}

	plinth1H := h * 0.048
	plinth2H := h * 0.036
	b.body.AddBox(0, footH+plinth1H*0.5, 0, w*1.04, plinth1H, d*1.05)
	b.body.AddBox(0, footH+plinth1H+plinth2H*0.5, 0, w*0.98, plinth2H, d*0.99)

	bodyBaseY := footH + plinth1H + plinth2H
	bodyH := h - bodyBaseY
	frontZ := d * 0.48
	backZ := -d * 0.48

	// 2. Arched cathedral wooden cabinet shell (extruded gothic-arch profile along Z).
	outerProf := mradCathedralArchProfile(w*0.46, bodyBaseY, bodyH, seg)
	b.body.addExtrudedProfileZ(outerProf, backZ, frontZ)

	// Decorative front arch molding rim proud of the front face.
	rimDepth := d * 0.045
	rimOuter := mradCathedralArchProfile(w*0.475, bodyBaseY, bodyH*1.01, seg)
	rimInner := mradCathedralArchProfile(w*0.405, bodyBaseY+bodyH*0.03, bodyH*0.91, seg)
	b.body.addExtrudedHollowRingZ(rimOuter, rimInner, frontZ-0.002, frontZ+rimDepth)

	// Side pilasters flanking the lower cathedral body.
	pilasterW := w * 0.065
	pilasterH := bodyH * 0.56
	for _, sx := range []float64{-1, 1} {
		b.body.AddBox(sx*(w*0.42), bodyBaseY+pilasterH*0.5, frontZ+rimDepth*0.35, pilasterW, pilasterH, rimDepth*1.1)
	}

	// 3. Recessed woven speaker cloth grille in the upper arched section.
	grilleBaseY := bodyBaseY + bodyH*0.34
	grilleH := bodyH * 0.52
	grilleProf := mradCathedralArchProfile(w*0.32, grilleBaseY, grilleH, seg)
	b.grille.addExtrudedProfileZ(grilleProf, frontZ-0.004, frontZ+0.006)

	// 4. Carved Gothic speaker fretwork over the woven cloth.
	fretZ := frontZ + 0.011
	fretThick := 0.008
	ribW := w * 0.022
	// Outer thin gothic arch frame over cloth.
	fretOuter := mradCathedralArchProfile(w*0.325, grilleBaseY, grilleH, seg)
	fretInner := mradCathedralArchProfile(w*0.285, grilleBaseY+grilleH*0.04, grilleH*0.92, seg)
	b.body.addExtrudedHollowRingZ(fretOuter, fretInner, frontZ+0.005, fretZ+fretThick*0.5)

	// Central vertical mullion + two flanking mullions.
	b.body.AddBox(0, grilleBaseY+grilleH*0.46, fretZ, ribW, grilleH*0.88, fretThick)
	for _, sx := range []float64{-1, 1} {
		b.body.AddBox(sx*w*0.13, grilleBaseY+grilleH*0.36, fretZ, ribW*0.85, grilleH*0.66, fretThick)
	}
	// Horizontal transom bar + pointed inner gothic arch ribs.
	b.body.AddBox(0, grilleBaseY+grilleH*0.42, fretZ, w*0.56, ribW*0.9, fretThick)
	apexY := grilleBaseY + grilleH*0.86
	midY := grilleBaseY + grilleH*0.42
	for _, sx := range []float64{-1, 1} {
		b.body.AddCylinderBetween(
			sx*w*0.24, midY, fretZ,
			0, apexY, fretZ,
			ribW*0.42, max(6, seg/3),
		)
		b.body.AddCylinderBetween(
			sx*w*0.13, midY, fretZ,
			sx*w*0.22, grilleBaseY+grilleH*0.64, fretZ,
			ribW*0.35, max(6, seg/3),
		)
	}
	// Rosette ring near the gothic apex.
	b.body.AddRingZ(0, grilleBaseY+grilleH*0.65, fretZ+0.001, w*0.055, w*0.036, fretThick, max(10, seg/2))

	// 5. Semicircular warm-amber backlit frequency dial window + antique brass bezel.
	dialY := bodyBaseY + bodyH*0.205
	dialR := math.Min(w*0.16, bodyH*0.12)
	dialZ := frontZ + 0.009
	b.dial.addSemicircleZ(0, dialY, dialZ, dialR, 0.008, max(12, seg))
	b.chrome.addSemicircleBezelZ(0, dialY, dialZ+0.002, dialR*1.16, dialR*0.95, 0.014, max(12, seg))
	// Brass bottom escutcheon bar under dial.
	b.chrome.AddBox(0, dialY-dialR*0.08, dialZ+0.004, dialR*2.32, dialR*0.18, 0.014)

	// Dial pointer needle rotated deterministically by seed.
	needleAngle := math.Pi * (0.22 + 0.56*rng.Float64())
	nx := math.Cos(needleAngle) * dialR * 0.84
	ny := math.Sin(needleAngle) * dialR * 0.84
	b.accent.AddCylinderBetween(0, dialY, dialZ+0.008, nx, dialY+ny, dialZ+0.008, dialR*0.032, 6)
	b.chrome.AddCylinderZ(0, dialY, dialZ+0.009, dialR*0.11, 0.007, max(8, seg/2))

	// 6. Row of Bakelite rotary knobs along the lower front apron.
	knobY := bodyBaseY + bodyH*0.105
	knobR := math.Min(w*0.055, bodyH*0.052)
	knobDepth := d * 0.075
	mradAddKnobRow(b, rng, cfg.knobs, -w*0.26, w*0.26, knobY, frontZ+0.006, knobR, knobDepth, seg)

	// 7. Rear ventilation backplate panel.
	b.accent.AddBox(0, bodyBaseY+bodyH*0.38, backZ-0.002, w*0.64, bodyH*0.64, 0.008)

	// Optional whip antenna if explicitly requested.
	if cfg.antennaLength > 0 {
		mradAddWhipAntenna(b, w*0.28, bodyBaseY+bodyH*0.72, backZ+d*0.08, 0.08, 0, cfg.antennaLength, seg)
	}
}

// mradBuildBoombox builds a 1980s silver-and-black twin-woofer street ghetto-blaster.
func mradBuildBoombox(cfg mradNormalizedOpts, rng *mradRNG, b *mradBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	seg := cfg.segments

	// 1. Rubber feet + main rectangular ABS chassis.
	footH := h * 0.035
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.accent.AddBox(sx*w*0.42, footH*0.5, sz*d*0.36, w*0.08, footH, d*0.16)
		}
	}

	bodyBaseY := footH
	bodyH := h * 0.78
	bodyCY := bodyBaseY + bodyH*0.5
	frontZ := d * 0.5
	b.body.AddBox(0, bodyCY, 0, w, bodyH, d)

	// Chrome outer perimeter frame & top/bottom accent strips.
	stripT := h * 0.022
	b.chrome.AddBox(0, bodyBaseY+bodyH-stripT*0.5, frontZ+0.003, w*0.99, stripT, 0.008)
	b.chrome.AddBox(0, bodyBaseY+stripT*0.5, frontZ+0.003, w*0.99, stripT, 0.008)
	for _, sx := range []float64{-1, 1} {
		b.chrome.AddBox(sx*(w*0.49), bodyCY, frontZ+0.003, w*0.018, bodyH, 0.008)
	}

	// 2. Twin large circular chrome-ringed woofers + upper tweeters.
	wooferX := w * 0.315
	wooferY := bodyBaseY + bodyH*0.45
	wooferR := math.Min(w*0.155, bodyH*0.38)
	for _, sx := range []float64{-1, 1} {
		cx := sx * wooferX
		// Recessed speaker cone + dust cap.
		b.grille.AddCylinderZ(cx, wooferY, frontZ-0.002, wooferR*0.94, 0.008, seg)
		b.grille.AddCylinderZ(cx, wooferY, frontZ+0.004, wooferR*0.62, 0.008, seg)
		b.accent.AddCylinderZ(cx, wooferY, frontZ+0.009, wooferR*0.28, 0.008, max(10, seg/2))
		// Gleaming chrome outer speaker trim ring.
		b.chrome.AddRingZ(cx, wooferY, frontZ+0.008, wooferR*1.04, wooferR*0.86, 0.014, seg)
		// Four chrome mounting lugs around woofer ring.
		for k := 0; k < 4; k++ {
			ang := math.Pi*0.25 + float64(k)*math.Pi*0.5
			b.chrome.AddCylinderZ(cx+math.Cos(ang)*wooferR*0.95, wooferY+math.Sin(ang)*wooferR*0.95, frontZ+0.013, wooferR*0.06, 0.006, 6)
		}
		// Upper corner tweeter.
		twX := sx * (w * 0.42)
		twY := bodyBaseY + bodyH*0.82
		twR := wooferR * 0.28
		b.grille.AddCylinderZ(twX, twY, frontZ+0.003, twR*0.86, 0.006, max(10, seg/2))
		b.chrome.AddRingZ(twX, twY, frontZ+0.006, twR, twR*0.76, 0.008, max(10, seg/2))
	}

	// 3. Center cassette tape deck door + transport keys.
	deckW := w * 0.24
	deckH := bodyH * 0.44
	deckY := bodyBaseY + bodyH*0.37
	b.body.AddBox(0, deckY, frontZ+0.006, deckW, deckH, 0.012)
	b.chrome.AddBox(0, deckY+deckH*0.5, frontZ+0.010, deckW+0.008, 0.007, 0.008)
	b.chrome.AddBox(0, deckY-deckH*0.5, frontZ+0.010, deckW+0.008, 0.007, 0.008)
	// Cassette window & twin tape reels.
	winW := deckW * 0.72
	winH := deckH * 0.44
	b.grille.AddBox(0, deckY+deckH*0.08, frontZ+0.011, winW, winH, 0.005)
	reelR := winH * 0.28
	for _, sx := range []float64{-1, 1} {
		b.chrome.AddRingZ(sx*winW*0.24, deckY+deckH*0.08, frontZ+0.014, reelR, reelR*0.48, 0.004, max(8, seg/2))
	}
	// 6 piano-style mechanical cassette keys below the door.
	keyY := bodyBaseY + bodyH*0.10
	keyW := (deckW * 0.92) / 6.0
	for i := 0; i < 6; i++ {
		kx := -deckW*0.46 + keyW*(float64(i)+0.5)
		keyCol := b.chrome
		if i == 0 { // red record button
			keyCol = b.accent
		}
		keyCol.AddBox(kx, keyY, frontZ+0.012, keyW*0.80, bodyH*0.075, 0.018)
	}

	// 4. Upper center glowing horizontal tuning scale & twin LED VU meters.
	dialW := w * 0.34
	dialH := bodyH * 0.14
	dialY := bodyBaseY + bodyH*0.84
	b.dial.AddBox(0, dialY, frontZ+0.006, dialW, dialH, 0.006)
	b.chrome.AddBox(0, dialY+dialH*0.52, frontZ+0.009, dialW+0.010, 0.006, 0.008)
	b.chrome.AddBox(0, dialY-dialH*0.52, frontZ+0.009, dialW+0.010, 0.006, 0.008)
	// Tuning needle marker.
	needleX := (-0.42 + 0.84*rng.Float64()) * dialW
	b.accent.AddBox(needleX, dialY, frontZ+0.011, 0.004, dialH*0.85, 0.005)

	// 5. Graphic equalizer sliders between dial and cassette deck.
	eqY := bodyBaseY + bodyH*0.66
	eqW := w * 0.26
	eqH := bodyH * 0.14
	eqBands := 5
	for i := 0; i < eqBands; i++ {
		t := float64(i)/float64(eqBands-1) - 0.5
		sx := t * eqW
		b.grille.AddBox(sx, eqY, frontZ+0.005, 0.005, eqH, 0.004)
		sliderOff := (-0.38 + 0.76*rng.Float64()) * eqH
		b.accent.AddBox(sx, eqY+sliderOff, frontZ+0.012, 0.013, 0.009, 0.012)
	}

	// 6. Top rotary knobs (volume, tuning, tone, balance).
	topY := bodyBaseY + bodyH
	knobR := math.Min(d*0.12, w*0.032)
	for i := 0; i < cfg.knobs; i++ {
		frac := 0.5
		if cfg.knobs > 1 {
			frac = float64(i) / float64(cfg.knobs-1)
		}
		kx := -w*0.36 + frac*(w*0.72)
		b.accent.AddCylinderY(kx, topY, d*0.18, knobR, knobR*0.92, h*0.055, max(10, seg/2))
		b.chrome.AddCylinderY(kx, topY+h*0.055, d*0.18, knobR*0.72, knobR*0.72, 0.004, max(10, seg/2))
	}

	// 7. Iconic top folding chrome carry handle spanning the chassis.
	handleSpan := w * 0.74
	handleTopY := h - h*0.03
	postR := math.Min(w, d) * 0.022
	for _, sx := range []float64{-1, 1} {
		b.chrome.AddCylinderY(sx*handleSpan*0.5, topY, -d*0.06, postR, postR, handleTopY-topY, max(8, seg/2))
		b.accent.AddBox(sx*handleSpan*0.5, topY+0.008, -d*0.06, postR*3.0, 0.018, postR*3.0)
	}
	b.chrome.AddCylinderBetween(-handleSpan*0.5, handleTopY, -d*0.06, handleSpan*0.5, handleTopY, -d*0.06, postR*1.05, max(10, seg/2))
	// Textured center grip sleeve on handle.
	b.accent.AddCylinderBetween(-handleSpan*0.22, handleTopY, -d*0.06, handleSpan*0.22, handleTopY, -d*0.06, postR*1.32, max(10, seg/2))

	// 8. Angled telescoping whip antenna on top-rear-right.
	if cfg.antennaLength > 0 {
		mradAddWhipAntenna(b, w*0.42, topY, -d*0.30, 0.18, -0.06, cfg.antennaLength, seg)
	}
}

// mradBuildMilitary builds an olive-drab PRC tactical field backpack radio with handset.
func mradBuildMilitary(cfg mradNormalizedOpts, rng *mradRNG, b *mradBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	seg := cfg.segments

	// 1. Rugged rubberized bottom bumper + battery pack lower section + upper transceiver chassis.
	bumperH := h * 0.045
	b.grille.AddBox(0, bumperH*0.5, 0, w*1.02, bumperH, d*1.02)

	battH := h * 0.28
	mainH := h * 0.56
	battCY := bumperH + battH*0.5
	mainBaseY := bumperH + battH
	mainCY := mainBaseY + mainH*0.5
	topY := mainBaseY + mainH
	frontZ := d * 0.5

	b.body.AddBox(0, battCY, 0, w*0.98, battH, d*0.98)
	b.body.AddBox(0, mainCY, 0, w, mainH, d)

	// Side quick-release battery latches.
	for _, sx := range []float64{-1, 1} {
		b.chrome.AddBox(sx*(w*0.515), mainBaseY, 0, w*0.035, h*0.11, d*0.26)
		b.accent.AddBox(sx*(w*0.505), mainBaseY-h*0.04, 0, w*0.025, h*0.035, d*0.30)
	}

	// Protective horizontal bumper ribs across front.
	b.grille.AddBox(0, mainBaseY+mainH*0.04, frontZ+0.004, w*0.94, h*0.024, 0.010)
	b.grille.AddBox(0, topY-h*0.025, frontZ+0.004, w*0.94, h*0.024, 0.010)

	// 2. Protective tubular steel roll bars on top-left and top-right corners.
	rollH := h - topY
	barR := math.Min(w, d) * 0.028
	for _, sx := range []float64{-1, 1} {
		rx := sx * w * 0.43
		b.chrome.AddCylinderY(rx, topY, frontZ*0.62, barR, barR, rollH*0.85, max(8, seg/2))
		b.chrome.AddCylinderY(rx, topY, -frontZ*0.62, barR, barR, rollH*0.85, max(8, seg/2))
		b.chrome.AddCylinderBetween(rx, topY+rollH*0.85, frontZ*0.62, rx, topY+rollH*0.85, -frontZ*0.62, barR, max(8, seg/2))
	}

	// 3. Night-vision green glowing frequency readout + armored bezel on upper front.
	dialW := w * 0.44
	dialH := mainH * 0.18
	dialY := topY - mainH*0.20
	b.dial.AddBox(-w*0.14, dialY, frontZ+0.005, dialW, dialH, 0.006)
	b.chrome.AddBox(-w*0.14, dialY+dialH*0.55, frontZ+0.008, dialW+0.012, 0.007, 0.010)
	b.chrome.AddBox(-w*0.14, dialY-dialH*0.55, frontZ+0.008, dialW+0.012, 0.007, 0.010)
	// Channel indicator marker.
	b.accent.AddBox(-w*0.14+(-0.35+0.70*rng.Float64())*dialW, dialY, frontZ+0.009, 0.004, dialH*0.8, 0.004)

	// 4. Frequency selector rotary dials on front control deck.
	knobY := mainBaseY + mainH*0.50
	knobR := math.Min(w*0.085, mainH*0.11)
	mradAddKnobRow(b, rng, cfg.knobs, -w*0.33, w*0.33, knobY, frontZ+0.005, knobR, d*0.13, seg)

	// Tactical toggle switches next to dial.
	for i := 0; i < 2; i++ {
		tx := w*0.22 + float64(i)*w*0.12
		ty := dialY
		b.chrome.AddCylinderZ(tx, ty, frontZ+0.006, 0.007, 0.008, 6)
		tiltY := 0.012
		if rng.Float64() < 0.5 {
			tiltY = -0.012
		}
		b.chrome.AddCylinderBetween(tx, ty, frontZ+0.010, tx, ty+tiltY, frontZ+0.026, 0.003, 6)
	}

	// 5. Recessed front perforated speaker/mic grate.
	spW := w * 0.56
	spH := mainH * 0.22
	spY := mainBaseY + mainH*0.20
	b.grille.AddBox(0, spY, frontZ+0.004, spW, spH, 0.006)
	for i := 0; i < 4; i++ {
		ly := spY - spH*0.36 + float64(i)*(spH*0.24)
		b.body.AddBox(0, ly, frontZ+0.008, spW*1.02, spH*0.09, 0.006)
	}

	// 6. Side-mounted rugged military handset microphone + helical coiled cord.
	hsX := w*0.5 + d*0.22
	hsBottomY := mainBaseY + mainH*0.14
	hsTopY := topY - mainH*0.06
	hsMidY := (hsBottomY + hsTopY) * 0.5
	// Cradle clip attached to right side of radio.
	b.chrome.AddBox(w*0.5+d*0.08, hsMidY, 0, d*0.16, mainH*0.14, d*0.22)
	// Curved handset grip bar.
	b.accent.AddCylinderBetween(hsX, hsBottomY, 0, hsX+0.010, hsMidY, 0, d*0.095, max(8, seg/2))
	b.accent.AddCylinderBetween(hsX+0.010, hsMidY, 0, hsX, hsTopY, 0, d*0.095, max(8, seg/2))
	// Earpiece & mouthpiece cups.
	b.accent.AddCylinderBetween(hsX, hsTopY, 0, hsX-d*0.16, hsTopY, 0, d*0.15, max(10, seg/2))
	b.grille.AddCylinderBetween(hsX-d*0.16, hsTopY, 0, hsX-d*0.18, hsTopY, 0, d*0.12, max(10, seg/2))
	b.accent.AddCylinderBetween(hsX, hsBottomY, 0, hsX-d*0.16, hsBottomY, 0, d*0.14, max(10, seg/2))
	b.grille.AddCylinderBetween(hsX-d*0.16, hsBottomY, 0, hsX-d*0.18, hsBottomY, 0, d*0.11, max(10, seg/2))
	// Push-to-talk (PTT) side switch on handset.
	b.chrome.AddBox(hsX+d*0.10, hsMidY, 0, d*0.06, mainH*0.18, d*0.10)

	// Helical coiled cord looping from handset bottom to front-right radio jack.
	mradAddCoiledCord(b.accent,
		hsX, hsBottomY-0.01, 0,
		w*0.36, battCY+battH*0.25, frontZ+0.01,
		10, 0.009, 0.0032, rng)
	// Audio jack socket.
	b.chrome.AddCylinderZ(w*0.36, battCY+battH*0.25, frontZ+0.008, 0.011, 0.014, 8)

	// 7. Tall flexible tactical whip antenna with spring base on top-left.
	if cfg.antennaLength > 0 {
		antX := -w * 0.30
		antZ := -d * 0.14
		// Heavy spring shock-mount base.
		b.chrome.AddCylinderY(antX, topY, antZ, 0.015, 0.012, 0.032, max(10, seg/2))
		mradAddWhipAntenna(b, antX, topY+0.032, antZ, -0.05, -0.04, cfg.antennaLength, seg)
	}
}

// mradBuildBakelite builds a streamlined 1950s rounded pastel Bakelite Art Deco kitchen radio.
func mradBuildBakelite(cfg mradNormalizedOpts, rng *mradRNG, b *mradBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	seg := cfg.segments

	// 1. Low cream molded feet.
	footH := h * 0.04
	for _, sx := range []float64{-1, 1} {
		b.accent.AddBox(sx*w*0.36, footH*0.5, 0, w*0.12, footH, d*0.72)
	}

	bodyBaseY := footH
	bodyH := h - footH
	frontZ := d * 0.48
	backZ := -d * 0.48

	// 2. Rounded Art Deco stadium-profile Bakelite cabinet extruded along Z.
	cornerR := math.Min(w*0.18, bodyH*0.32)
	outerProf := mradRoundedRectProfile(w, bodyH, cornerR, bodyBaseY, seg)
	b.body.addExtrudedProfileZ(outerProf, backZ, frontZ)

	// Subtle wrap-around Art Deco front bezel lip.
	lipOuter := mradRoundedRectProfile(w*0.97, bodyH*0.94, cornerR*0.92, bodyBaseY+bodyH*0.03, seg)
	lipInner := mradRoundedRectProfile(w*0.89, bodyH*0.82, cornerR*0.78, bodyBaseY+bodyH*0.09, seg)
	b.body.addExtrudedHollowRingZ(lipOuter, lipInner, frontZ-0.002, frontZ+0.010)

	// 3. Cream woven speaker cloth bay + bold horizontal chrome louver grille bars.
	grilleW := w * 0.56
	grilleH := bodyH * 0.54
	grilleX := -w * 0.14
	grilleY := bodyBaseY + bodyH*0.52
	b.grille.AddBox(grilleX, grilleY, frontZ+0.004, grilleW, grilleH, 0.006)

	louverCount := 6
	for i := 0; i < louverCount; i++ {
		frac := (float64(i)+0.5)/float64(louverCount) - 0.5
		ly := grilleY + frac*grilleH*0.86
		b.chrome.AddBox(grilleX, ly, frontZ+0.011, grilleW*1.04, grilleH*0.052, 0.010)
	}
	// Vertical center Art Deco chrome accent spine over louvers.
	b.chrome.AddBox(grilleX, grilleY, frontZ+0.014, w*0.022, grilleH*1.04, 0.010)

	// 4. Glowing horizontal slide-rule tuning scale on right/upper section.
	dialW := w * 0.24
	dialH := bodyH * 0.50
	dialX := w * 0.29
	dialY := bodyBaseY + bodyH*0.52
	b.dial.AddBox(dialX, dialY, frontZ+0.006, dialW, dialH, 0.006)
	// Chrome rectangular frame around dial.
	b.chrome.AddBox(dialX, dialY+dialH*0.52, frontZ+0.010, dialW+0.010, 0.006, 0.010)
	b.chrome.AddBox(dialX, dialY-dialH*0.52, frontZ+0.010, dialW+0.010, 0.006, 0.010)
	b.chrome.AddBox(dialX-dialW*0.52, dialY, frontZ+0.010, 0.006, dialH+0.010, 0.010)
	b.chrome.AddBox(dialX+dialW*0.52, dialY, frontZ+0.010, 0.006, dialH+0.010, 0.010)
	// Slide-rule tuning pointer bar.
	pointerY := dialY + (-0.38+0.76*rng.Float64())*dialH
	b.accent.AddBox(dialX, pointerY, frontZ+0.012, dialW*0.86, 0.004, 0.005)

	// 5. Cream Bakelite rotary tuning & volume knobs along lower apron.
	knobY := bodyBaseY + bodyH*0.155
	knobR := math.Min(w*0.062, bodyH*0.105)
	mradAddKnobRow(b, rng, cfg.knobs, -w*0.26, w*0.26, knobY, frontZ+0.007, knobR, d*0.11, seg)

	// Decorative chrome brand emblem bar between knobs.
	b.chrome.AddBox(0, knobY, frontZ+0.009, w*0.16, bodyH*0.045, 0.006)

	// Optional whip antenna if explicitly requested.
	if cfg.antennaLength > 0 {
		mradAddWhipAntenna(b, w*0.32, bodyBaseY+bodyH, backZ+d*0.12, 0.12, -0.05, cfg.antennaLength, seg)
	}
}

// mradBuildHam builds a heavy brushed-steel amateur shortwave desktop transceiver with gooseneck mic.
func mradBuildHam(cfg mradNormalizedOpts, rng *mradRNG, b *mradBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	seg := cfg.segments

	// 1. Rubber desk feet (slightly taller in front for ergonomic viewing).
	footH := h * 0.06
	footR := math.Min(w, d) * 0.045
	for _, sx := range []float64{-1, 1} {
		b.accent.AddCylinderY(sx*w*0.42, 0, d*0.36, footR, footR*0.88, footH, max(8, seg/2))
		b.accent.AddCylinderY(sx*w*0.42, 0, -d*0.36, footR, footR*0.88, footH*0.85, max(8, seg/2))
	}

	bodyBaseY := footH
	bodyH := h - footH
	bodyCY := bodyBaseY + bodyH*0.5
	frontZ := d * 0.5
	backZ := -d * 0.5

	// Heavy brushed-steel transceiver cabinet + recessed front faceplate bezel.
	b.body.AddBox(0, bodyCY, 0, w, bodyH, d)
	b.chrome.AddBox(0, bodyBaseY+bodyH-0.005, frontZ+0.003, w*0.99, 0.008, 0.008)
	b.chrome.AddBox(0, bodyBaseY+0.005, frontZ+0.003, w*0.99, 0.008, 0.008)

	// Top cooling ventilation louver array.
	ventSlots := 7
	for i := 0; i < ventSlots; i++ {
		vz := -d*0.30 + float64(i)*(d*0.60/float64(ventSlots-1))
		b.grille.AddBox(0, bodyBaseY+bodyH+0.001, vz, w*0.72, 0.004, d*0.032)
	}

	// Front left/right rack grab handles.
	handleR := math.Min(w, h) * 0.022
	for _, sx := range []float64{-1, 1} {
		hx := sx * (w * 0.46)
		b.chrome.AddCylinderBetween(hx, bodyBaseY+bodyH*0.20, frontZ, hx, bodyBaseY+bodyH*0.20, frontZ+0.028, handleR, max(8, seg/2))
		b.chrome.AddCylinderBetween(hx, bodyBaseY+bodyH*0.80, frontZ, hx, bodyBaseY+bodyH*0.80, frontZ+0.028, handleR, max(8, seg/2))
		b.chrome.AddCylinderBetween(hx, bodyBaseY+bodyH*0.20, frontZ+0.028, hx, bodyBaseY+bodyH*0.80, frontZ+0.028, handleR, max(8, seg/2))
	}

	// 2. Glowing analog S-meter on upper-left + glowing frequency readout center-right.
	meterW := w * 0.24
	meterH := bodyH * 0.34
	meterX := -w * 0.26
	meterY := bodyBaseY + bodyH*0.68
	b.dial.AddBox(meterX, meterY, frontZ+0.005, meterW, meterH, 0.006)
	b.chrome.AddBox(meterX, meterY+meterH*0.52, frontZ+0.009, meterW+0.010, 0.006, 0.010)
	b.chrome.AddBox(meterX, meterY-meterH*0.52, frontZ+0.009, meterW+0.010, 0.006, 0.010)
	// Analog S-meter pivoting needle.
	sAng := math.Pi * (0.28 + 0.44*rng.Float64())
	b.accent.AddCylinderBetween(
		meterX, meterY-meterH*0.36, frontZ+0.009,
		meterX+math.Cos(sAng)*meterH*0.72, meterY-meterH*0.36+math.Sin(sAng)*meterH*0.72, frontZ+0.009,
		0.0022, 6,
	)

	// Digital/analog VFO frequency readout window.
	freqW := w * 0.34
	freqH := bodyH * 0.20
	freqX := w * 0.14
	freqY := bodyBaseY + bodyH*0.74
	b.dial.AddBox(freqX, freqY, frontZ+0.005, freqW, freqH, 0.006)
	b.chrome.AddBox(freqX, freqY+freqH*0.54, frontZ+0.009, freqW+0.008, 0.005, 0.009)
	b.chrome.AddBox(freqX, freqY-freqH*0.54, frontZ+0.009, freqW+0.008, 0.005, 0.009)

	// 3. Large weighted VFO tuning flywheel knob (center-right).
	vfoX := w * 0.14
	vfoY := bodyBaseY + bodyH*0.36
	vfoR := math.Min(w*0.105, bodyH*0.24)
	vfoD := d * 0.11
	b.accent.AddCylinderZ(vfoX, vfoY, frontZ+vfoD*0.45, vfoR, vfoD*0.90, seg)
	b.chrome.AddRingZ(vfoX, vfoY, frontZ+vfoD*0.92, vfoR*0.98, vfoR*0.76, 0.008, seg)
	// Finger-spinner dimple.
	spinAng := rng.Float64() * math.Pi * 2
	b.chrome.AddCylinderZ(vfoX+math.Cos(spinAng)*vfoR*0.56, vfoY+math.Sin(spinAng)*vfoR*0.56, frontZ+vfoD*0.95, vfoR*0.14, 0.006, max(8, seg/2))

	// 4. Secondary rotary knobs (knobs - 1) on lower-left and far-right.
	subKnobs := cfg.knobs - 1
	if subKnobs > 0 {
		subR := math.Min(w*0.036, bodyH*0.095)
		mradAddKnobRow(b, rng, subKnobs, -w*0.36, -w*0.04, bodyBaseY+bodyH*0.24, frontZ+0.004, subR, d*0.075, seg)
	}

	// 5. Row of chrome toggle switches below the S-meter.
	for i := 0; i < 4; i++ {
		tx := -w*0.35 + float64(i)*(w*0.068)
		ty := bodyBaseY + bodyH*0.42
		b.chrome.AddCylinderZ(tx, ty, frontZ+0.005, 0.0055, 0.008, 6)
		tilt := 0.011
		if rng.Float64() < 0.5 {
			tilt = -0.011
		}
		b.chrome.AddCylinderBetween(tx, ty, frontZ+0.009, tx, ty+tilt, frontZ+0.025, 0.0025, 6)
	}

	// 6. Accompanying desktop gooseneck microphone positioned to the right of the transceiver.
	micBaseX := w*0.5 + w*0.18
	micBaseZ := d * 0.14
	micBaseR := math.Min(w, d) * 0.16
	micBaseH := bodyH * 0.14
	b.accent.AddCylinderY(micBaseX, 0, micBaseZ, micBaseR, micBaseR*0.84, micBaseH, max(12, seg))
	// PTT transmit bar on mic base.
	b.chrome.AddBox(micBaseX, micBaseH+0.004, micBaseZ+micBaseR*0.46, micBaseR*0.72, 0.008, micBaseR*0.28)
	// Curved gooseneck stem rising and curving toward the operator (+Z).
	neckSteps := 6
	prevX, prevY, prevZ := micBaseX, micBaseH, micBaseZ-micBaseR*0.18
	neckR := 0.0055
	neckH := bodyH * 1.15
	for i := 1; i <= neckSteps; i++ {
		t := float64(i) / float64(neckSteps)
		curX := micBaseX - math.Sin(t*math.Pi*0.4)*w*0.03
		curY := micBaseH + math.Sin(t*math.Pi*0.62)*neckH
		curZ := micBaseZ - micBaseR*0.18 + t*t*d*0.26
		b.chrome.AddCylinderBetween(prevX, prevY, prevZ, curX, curY, curZ, neckR, max(8, seg/2))
		prevX, prevY, prevZ = curX, curY, curZ
	}
	// Microphone capsule head.
	b.grille.AddCylinderBetween(prevX, prevY, prevZ, prevX, prevY+0.006, prevZ+0.034, 0.015, max(10, seg/2))
	b.chrome.AddRingZ(prevX, prevY+0.003, prevZ+0.017, 0.0165, 0.013, 0.005, max(10, seg/2))
	// Cable from mic base into front-right transceiver jack.
	jackX := w * 0.36
	jackY := bodyBaseY + bodyH*0.22
	b.chrome.AddCylinderZ(jackX, jackY, frontZ+0.007, 0.009, 0.012, 8)
	b.accent.AddCylinderBetween(micBaseX-micBaseR*0.75, micBaseH*0.4, micBaseZ, jackX+0.02, 0.008, frontZ+0.02, 0.0038, 6)
	b.accent.AddCylinderBetween(jackX+0.02, 0.008, frontZ+0.02, jackX, jackY, frontZ+0.012, 0.0038, 6)

	// 7. Rear SO-239 coax connector & whip/shortwave mast.
	if cfg.antennaLength > 0 {
		b.chrome.AddCylinderZ(-w*0.32, bodyBaseY+bodyH*0.65, backZ-0.010, 0.012, 0.018, 8)
		mradAddWhipAntenna(b, -w*0.32, bodyBaseY+bodyH*0.65, backZ-0.018, -0.06, -0.10, cfg.antennaLength, seg)
	}
}

// ============================================================================
// Shared Component Helpers
// ============================================================================

func mradAddKnobRow(b *mradBuckets, rng *mradRNG, count int, xMin, xMax, y, frontZ, radius, depth float64, seg int) {
	if count <= 0 {
		return
	}
	knobSeg := max(10, seg/2)
	for i := 0; i < count; i++ {
		x := (xMin + xMax) * 0.5
		if count > 1 {
			x = xMin + float64(i)*(xMax-xMin)/float64(count-1)
		}
		// Base skirt + main fluted knob drum + chrome center cap + indicator pointer.
		b.accent.AddCylinderZ(x, y, frontZ+depth*0.18, radius*1.08, depth*0.36, knobSeg)
		b.accent.AddCylinderZ(x, y, frontZ+depth*0.62, radius*0.88, depth*0.58, knobSeg)
		b.chrome.AddCylinderZ(x, y, frontZ+depth*0.94, radius*0.52, depth*0.10, knobSeg)
		ang := -math.Pi*0.75 + rng.Float64()*math.Pi*1.5
		b.chrome.AddCylinderBetween(
			x, y, frontZ+depth*0.96,
			x+math.Cos(ang)*radius*0.82, y+math.Sin(ang)*radius*0.82, frontZ+depth*0.96,
			radius*0.09, 6,
		)
	}
}

func mradAddWhipAntenna(b *mradBuckets, baseX, baseY, baseZ, tiltX, tiltZ, length float64, seg int) {
	if length <= 0 {
		return
	}
	// Normalize direction vector (tiltX, 1, tiltZ).
	dx, dy, dz := mradNormalize3(tiltX, 1.0, tiltZ)
	// Swivel chrome base mount.
	b.chrome.AddCylinderY(baseX, baseY-0.004, baseZ, 0.008, 0.007, 0.014, max(8, seg/2))

	// 4 telescoping stepped segments.
	stages := 4
	baseR := 0.0042
	prevX, prevY, prevZ := baseX, baseY+0.008, baseZ
	stageLen := length / float64(stages)
	for s := 0; s < stages; s++ {
		r := baseR * (1.0 - 0.17*float64(s))
		nextX := prevX + dx*stageLen
		nextY := prevY + dy*stageLen
		nextZ := prevZ + dz*stageLen
		b.chrome.AddCylinderBetween(prevX, prevY, prevZ, nextX, nextY, nextZ, r, max(6, seg/3))
		prevX, prevY, prevZ = nextX, nextY, nextZ
	}
	// Small chrome ball tip at the end of the whip.
	b.chrome.AddCylinderBetween(
		prevX-dx*0.003, prevY-dy*0.003, prevZ-dz*0.003,
		prevX+dx*0.007, prevY+dy*0.007, prevZ+dz*0.007,
		baseR*0.92, max(6, seg/3),
	)
}

func mradAddCoiledCord(m *mradSubmesh, ax, ay, az, bx, by, bz float64, coils int, coilR, wireR float64, rng *mradRNG) {
	steps := coils * 8
	if steps < 16 {
		steps = 16
	}
	phase := rng.Float64() * math.Pi * 2
	sag := 0.035 + 0.01*rng.Float64()
	var prevX, prevY, prevZ float64
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		// Catenary-like drape between endpoints.
		cx := ax + (bx-ax)*t
		cy := ay + (by-ay)*t - math.Sin(t*math.Pi)*sag
		cz := az + (bz-az)*t + math.Sin(t*math.Pi)*0.02
		ang := phase + t*float64(coils)*math.Pi*2
		// Taper coil radius near ends for neat attachment.
		env := math.Sin(t * math.Pi)
		r := coilR * (0.25 + 0.75*env)
		px := cx + math.Cos(ang)*r
		py := cy + math.Sin(ang)*r*0.5
		pz := cz + math.Sin(ang)*r
		if i > 0 {
			m.AddCylinderBetween(prevX, prevY, prevZ, px, py, pz, wireR, 6)
		}
		prevX, prevY, prevZ = px, py, pz
	}
}

// mradCathedralArchProfile returns a CCW 2D profile (x, y) of a 1930s gothic cathedral arch.
func mradCathedralArchProfile(halfW, baseY, height float64, seg int) [][2]float64 {
	archSteps := max(8, seg)
	shoulderY := baseY + height*0.54
	archH := height * 0.46
	pts := make([][2]float64, 0, archSteps+3)
	// Bottom-left -> bottom-right -> right shoulder -> arch over top -> left shoulder.
	pts = append(pts, [2]float64{-halfW, baseY})
	pts = append(pts, [2]float64{halfW, baseY})
	for i := 0; i <= archSteps; i++ {
		t := float64(i) / float64(archSteps)
		ang := t * math.Pi
		// Slightly pointed gothic arch shaping.
		x := math.Cos(ang) * halfW
		y := shoulderY + math.Pow(math.Sin(ang), 0.82)*archH
		pts = append(pts, [2]float64{x, y})
	}
	return pts
}

// mradRoundedRectProfile returns a CCW 2D profile (x, y) of a rounded rectangle centered at X=0.
func mradRoundedRectProfile(w, h, r, baseY float64, seg int) [][2]float64 {
	r = math.Min(r, math.Min(w*0.48, h*0.48))
	cornerSeg := max(3, seg/4)
	hw := w*0.5 - r
	cyBot := baseY + r
	cyTop := baseY + h - r
	corners := []struct {
		cx, cy, a0, a1 float64
	}{
		{hw, cyBot, -math.Pi * 0.5, 0},
		{hw, cyTop, 0, math.Pi * 0.5},
		{-hw, cyTop, math.Pi * 0.5, math.Pi},
		{-hw, cyBot, math.Pi, math.Pi * 1.5},
	}
	pts := make([][2]float64, 0, 4*(cornerSeg+1))
	for _, c := range corners {
		for i := 0; i <= cornerSeg; i++ {
			t := float64(i) / float64(cornerSeg)
			ang := c.a0 + t*(c.a1-c.a0)
			pts = append(pts, [2]float64{c.cx + math.Cos(ang)*r, c.cy + math.Sin(ang)*r})
		}
	}
	return pts
}

func mradGroundBuckets(b *mradBuckets) {
	all := []*mradSubmesh{b.body, b.grille, b.chrome, b.dial, b.accent}
	minY := math.Inf(1)
	for _, m := range all {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	dy := float32(-minY)
	for _, m := range all {
		for i := range m.positions {
			m.positions[i].Y += dy
		}
	}
}

// ============================================================================
// Low-Level Geometry Primitives
// ============================================================================

type mradSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mradSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mradNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mradSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mradSubmesh) AddQuad(
	ax, ay, az, bx, by, bz, cx, cy, cz, dx, dy, dz float64,
	nx, ny, nz float64,
) {
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, 0, 0)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, 1, 0)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, 1, 1)
	id := m.AddVertex(dx, dy, dz, nx, ny, nz, 0, 1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func (m *mradSubmesh) AddBox(cx, cy, cz, w, h, d float64) {
	hw, hh, hd := w*0.5, h*0.5, d*0.5
	x0, x1 := cx-hw, cx+hw
	y0, y1 := cy-hh, cy+hh
	z0, z1 := cz-hd, cz+hd

	// +Z front
	m.AddQuad(x0, y0, z1, x1, y0, z1, x1, y1, z1, x0, y1, z1, 0, 0, 1)
	// -Z back
	m.AddQuad(x1, y0, z0, x0, y0, z0, x0, y1, z0, x1, y1, z0, 0, 0, -1)
	// +X right
	m.AddQuad(x1, y0, z1, x1, y0, z0, x1, y1, z0, x1, y1, z1, 1, 0, 0)
	// -X left
	m.AddQuad(x0, y0, z0, x0, y0, z1, x0, y1, z1, x0, y1, z0, -1, 0, 0)
	// +Y top
	m.AddQuad(x0, y1, z1, x1, y1, z1, x1, y1, z0, x0, y1, z0, 0, 1, 0)
	// -Y bottom
	m.AddQuad(x0, y0, z0, x1, y0, z0, x1, y0, z1, x0, y0, z1, 0, -1, 0)
}

func (m *mradSubmesh) AddCylinderY(cx, y0, cz, rBot, rTop, h float64, seg int) {
	if h <= 0 || seg < 3 {
		return
	}
	y1 := y0 + h
	// Side wall
	for i := 0; i < seg; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(seg)
		a1 := float64(i+1) * 2 * math.Pi / float64(seg)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		slope := (rBot - rTop) / h
		n0x, n0y, n0z := mradNormalize3(c0, slope, s0)
		n1x, n1y, n1z := mradNormalize3(c1, slope, s1)
		u0 := float64(i) / float64(seg)
		u1 := float64(i+1) / float64(seg)

		v0 := m.AddVertex(cx+c0*rBot, y0, cz+s0*rBot, n0x, n0y, n0z, u0, 0)
		v1 := m.AddVertex(cx+c1*rBot, y0, cz+s1*rBot, n1x, n1y, n1z, u1, 0)
		v2 := m.AddVertex(cx+c1*rTop, y1, cz+s1*rTop, n1x, n1y, n1z, u1, 1)
		v3 := m.AddVertex(cx+c0*rTop, y1, cz+s0*rTop, n0x, n0y, n0z, u0, 1)
		m.AddTri(v0, v2, v1)
		m.AddTri(v0, v3, v2)
	}
	// Top cap
	if rTop > 0 {
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, seg)
		for i := 0; i < seg; i++ {
			a := float64(i) * 2 * math.Pi / float64(seg)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.AddVertex(cx+c*rTop, y1, cz+s*rTop, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < seg; i++ {
			m.AddTri(center, ring[(i+1)%seg], ring[i])
		}
	}
	// Bottom cap
	if rBot > 0 {
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, seg)
		for i := 0; i < seg; i++ {
			a := float64(i) * 2 * math.Pi / float64(seg)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.AddVertex(cx+c*rBot, y0, cz+s*rBot, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < seg; i++ {
			m.AddTri(center, ring[i], ring[(i+1)%seg])
		}
	}
}

func (m *mradSubmesh) AddCylinderZ(cx, cy, cz, r, depth float64, seg int) {
	m.AddCylinderBetween(cx, cy, cz-depth*0.5, cx, cy, cz+depth*0.5, r, seg)
}

func (m *mradSubmesh) AddCylinderBetween(ax, ay, az, bx, by, bz, r float64, seg int) {
	if r <= 0 || seg < 3 {
		return
	}
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length
	// Build orthonormal basis (tx, ty, tz) and (px, py, pz) perpendicular to u.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	tx, ty, tz := mradCross3(uy, uz, ux, refY, refZ, refX)
	tx, ty, tz = mradNormalize3(tx, ty, tz)
	px, py, pz := mradCross3(uy, uz, ux, ty, tz, tx)
	px, py, pz = mradNormalize3(px, py, pz)

	for i := 0; i < seg; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(seg)
		a1 := float64(i+1) * 2 * math.Pi / float64(seg)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		n0x := c0*tx + s0*px
		n0y := c0*ty + s0*py
		n0z := c0*tz + s0*pz
		n1x := c1*tx + s1*px
		n1y := c1*ty + s1*py
		n1z := c1*tz + s1*pz

		u0 := float64(i) / float64(seg)
		u1 := float64(i+1) / float64(seg)

		v0 := m.AddVertex(ax+n0x*r, ay+n0y*r, az+n0z*r, n0x, n0y, n0z, u0, 0)
		v1 := m.AddVertex(ax+n1x*r, ay+n1y*r, az+n1z*r, n1x, n1y, n1z, u1, 0)
		v2 := m.AddVertex(bx+n1x*r, by+n1y*r, bz+n1z*r, n1x, n1y, n1z, u1, 1)
		v3 := m.AddVertex(bx+n0x*r, by+n0y*r, bz+n0z*r, n0x, n0y, n0z, u0, 1)
		m.AddTri(v0, v1, v2)
		m.AddTri(v0, v2, v3)
	}

	// End caps
	ca := m.AddVertex(ax, ay, az, -ux, -uy, -uz, 0.5, 0.5)
	cb := m.AddVertex(bx, by, bz, ux, uy, uz, 0.5, 0.5)
	ringA := make([]uint32, seg)
	ringB := make([]uint32, seg)
	for i := 0; i < seg; i++ {
		a := float64(i) * 2 * math.Pi / float64(seg)
		c, s := math.Cos(a), math.Sin(a)
		nx := c*tx + s*px
		ny := c*ty + s*py
		nz := c*tz + s*pz
		ringA[i] = m.AddVertex(ax+nx*r, ay+ny*r, az+nz*r, -ux, -uy, -uz, 0.5+0.5*c, 0.5+0.5*s)
		ringB[i] = m.AddVertex(bx+nx*r, by+ny*r, bz+nz*r, ux, uy, uz, 0.5+0.5*c, 0.5+0.5*s)
	}
	for i := 0; i < seg; i++ {
		ni := (i + 1) % seg
		m.AddTri(ca, ringA[ni], ringA[i])
		m.AddTri(cb, ringB[i], ringB[ni])
	}
}

func (m *mradSubmesh) AddRingZ(cx, cy, cz, rOuter, rInner, depth float64, seg int) {
	z0, z1 := cz-depth*0.5, cz+depth*0.5
	for i := 0; i < seg; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(seg)
		a1 := float64(i+1) * 2 * math.Pi / float64(seg)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(seg)
		u1 := float64(i+1) / float64(seg)

		ox0, oy0 := cx+c0*rOuter, cy+s0*rOuter
		ox1, oy1 := cx+c1*rOuter, cy+s1*rOuter
		ix0, iy0 := cx+c0*rInner, cy+s0*rInner
		ix1, iy1 := cx+c1*rInner, cy+s1*rInner

		// Front face (+Z)
		m.AddQuad(ix0, iy0, z1, ox0, oy0, z1, ox1, oy1, z1, ix1, iy1, z1, 0, 0, 1)
		// Back face (-Z)
		m.AddQuad(ox0, oy0, z0, ix0, iy0, z0, ix1, iy1, z0, ox1, oy1, z0, 0, 0, -1)
		// Outer cylinder wall
		v0 := m.AddVertex(ox0, oy0, z0, c0, s0, 0, u0, 0)
		v1 := m.AddVertex(ox1, oy1, z0, c1, s1, 0, u1, 0)
		v2 := m.AddVertex(ox1, oy1, z1, c1, s1, 0, u1, 1)
		v3 := m.AddVertex(ox0, oy0, z1, c0, s0, 0, u0, 1)
		m.AddTri(v0, v1, v2)
		m.AddTri(v0, v2, v3)
		// Inner cylinder wall
		w0 := m.AddVertex(ix0, iy0, z1, -c0, -s0, 0, u0, 1)
		w1 := m.AddVertex(ix1, iy1, z1, -c1, -s1, 0, u1, 1)
		w2 := m.AddVertex(ix1, iy1, z0, -c1, -s1, 0, u1, 0)
		w3 := m.AddVertex(ix0, iy0, z0, -c0, -s0, 0, u0, 0)
		m.AddTri(w0, w1, w2)
		m.AddTri(w0, w2, w3)
	}
}

func (m *mradSubmesh) addSemicircleZ(cx, cy, cz, r, depth float64, seg int) {
	z0, z1 := cz-depth*0.5, cz+depth*0.5
	cF := m.AddVertex(cx, cy, z1, 0, 0, 1, 0.5, 0.0)
	cB := m.AddVertex(cx, cy, z0, 0, 0, -1, 0.5, 0.0)
	fRing := make([]uint32, seg+1)
	bRing := make([]uint32, seg+1)
	for i := 0; i <= seg; i++ {
		ang := float64(i) * math.Pi / float64(seg)
		c, s := math.Cos(ang), math.Sin(ang)
		fRing[i] = m.AddVertex(cx+c*r, cy+s*r, z1, 0, 0, 1, 0.5+0.5*c, s)
		bRing[i] = m.AddVertex(cx+c*r, cy+s*r, z0, 0, 0, -1, 0.5+0.5*c, s)
	}
	for i := 0; i < seg; i++ {
		m.AddTri(cF, fRing[i], fRing[i+1])
		m.AddTri(cB, bRing[i+1], bRing[i])
	}
}

func (m *mradSubmesh) addSemicircleBezelZ(cx, cy, cz, rOuter, rInner, depth float64, seg int) {
	z0, z1 := cz-depth*0.5, cz+depth*0.5
	for i := 0; i < seg; i++ {
		a0 := float64(i) * math.Pi / float64(seg)
		a1 := float64(i+1) * math.Pi / float64(seg)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		ox0, oy0 := cx+c0*rOuter, cy+s0*rOuter
		ox1, oy1 := cx+c1*rOuter, cy+s1*rOuter
		ix0, iy0 := cx+c0*rInner, cy+s0*rInner
		ix1, iy1 := cx+c1*rInner, cy+s1*rInner

		m.AddQuad(ix0, iy0, z1, ox0, oy0, z1, ox1, oy1, z1, ix1, iy1, z1, 0, 0, 1)
		m.AddQuad(ox0, oy0, z0, ix0, iy0, z0, ix1, iy1, z0, ox1, oy1, z0, 0, 0, -1)
		m.AddQuad(ox0, oy0, z0, ox1, oy1, z0, ox1, oy1, z1, ox0, oy0, z1, c0+c1, s0+s1, 0)
		m.AddQuad(ix0, iy0, z1, ix1, iy1, z1, ix1, iy1, z0, ix0, iy0, z0, -(c0 + c1), -(s0 + s1), 0)
	}
}

// addExtrudedProfileZ extrudes a convex/star-shaped CCW 2D profile along Z from z0 to z1.
func (m *mradSubmesh) addExtrudedProfileZ(pts [][2]float64, z0, z1 float64) {
	n := len(pts)
	if n < 3 {
		return
	}
	var cx, cy float64
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		cx += p[0]
		cy += p[1]
		if p[0] < minX {
			minX = p[0]
		}
		if p[0] > maxX {
			maxX = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	cx /= float64(n)
	cy /= float64(n)
	spanX := math.Max(1e-6, maxX-minX)
	spanY := math.Max(1e-6, maxY-minY)

	// Front (+Z) and back (-Z) caps using fan from centroid.
	cF := m.AddVertex(cx, cy, z1, 0, 0, 1, (cx-minX)/spanX, (cy-minY)/spanY)
	cB := m.AddVertex(cx, cy, z0, 0, 0, -1, (cx-minX)/spanX, (cy-minY)/spanY)
	fVerts := make([]uint32, n)
	bVerts := make([]uint32, n)
	for i, p := range pts {
		u := (p[0] - minX) / spanX
		v := (p[1] - minY) / spanY
		fVerts[i] = m.AddVertex(p[0], p[1], z1, 0, 0, 1, u, v)
		bVerts[i] = m.AddVertex(p[0], p[1], z0, 0, 0, -1, u, v)
	}
	for i := 0; i < n; i++ {
		ni := (i + 1) % n
		m.AddTri(cF, fVerts[i], fVerts[ni])
		m.AddTri(cB, bVerts[ni], bVerts[i])

		// Side quad with outward edge normal.
		p0, p1 := pts[i], pts[ni]
		ex, ey := p1[0]-p0[0], p1[1]-p0[1]
		if math.Hypot(ex, ey) < 1e-8 {
			continue
		}
		nx, ny, nz := mradNormalize3(ey, -ex, 0)
		m.AddQuad(p0[0], p0[1], z0, p1[0], p1[1], z0, p1[0], p1[1], z1, p0[0], p0[1], z1, nx, ny, nz)
	}
}

// addExtrudedHollowRingZ extrudes a hollow ring between matching outer and inner CCW 2D profiles.
func (m *mradSubmesh) addExtrudedHollowRingZ(outer, inner [][2]float64, z0, z1 float64) {
	n := len(outer)
	if n < 3 || len(inner) != n {
		return
	}
	for i := 0; i < n; i++ {
		ni := (i + 1) % n
		o0, o1 := outer[i], outer[ni]
		i0, i1 := inner[i], inner[ni]

		// Front (+Z) & back (-Z) faces
		m.AddQuad(i0[0], i0[1], z1, o0[0], o0[1], z1, o1[0], o1[1], z1, i1[0], i1[1], z1, 0, 0, 1)
		m.AddQuad(o0[0], o0[1], z0, i0[0], i0[1], z0, i1[0], i1[1], z0, o1[0], o1[1], z0, 0, 0, -1)

		// Outer side wall
		oex, oey := o1[0]-o0[0], o1[1]-o0[1]
		if math.Hypot(oex, oey) > 1e-8 {
			nx, ny, nz := mradNormalize3(oey, -oex, 0)
			m.AddQuad(o0[0], o0[1], z0, o1[0], o1[1], z0, o1[0], o1[1], z1, o0[0], o0[1], z1, nx, ny, nz)
		}
		// Inner side wall
		iex, iey := i1[0]-i0[0], i1[1]-i0[1]
		if math.Hypot(iex, iey) > 1e-8 {
			nx, ny, nz := mradNormalize3(-iey, iex, 0)
			m.AddQuad(i0[0], i0[1], z1, i1[0], i1[1], z1, i1[0], i1[1], z0, i0[0], i0[1], z0, nx, ny, nz)
		}
	}
}

// ============================================================================
// Math, Color, PRNG & Atomic IO Utilities
// ============================================================================

type mradRNG struct {
	state uint64
}

func mradNewRNG(seed int64) *mradRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mradRNG{state: s}
}

func (r *mradRNG) NextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mradRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / float64(1<<53)
}

func mradIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mradNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

// mradCross3 computes cross product for shifted components (ay,az,ax) x (by,bz,bx) -> (cx,cy,cz).
func mradCross3(ay, az, ax, by, bz, bx float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mradVec4(c [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1.0}
}

func mradCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mradParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	if len(s) != 7 || s[0] != '#' {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{mradSRGBToLinear(r), mradSRGBToLinear(g), mradSRGBToLinear(b)}, nil
}

func mradSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mradWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshradio-*.tmp")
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
