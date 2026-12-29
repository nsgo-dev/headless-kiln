package meshsp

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

var MeshspyglassCommand = &clikit.Command{
	Name:    "meshspyglass",
	Summary: "Generate procedural nautical spyglass, field binoculars, lookout pedestal, and steampunk scope GLBs (pirate, stand, binoculars, lookout, steampunk, cased)",
	Define:  mspgDefine,
}

const (
	mspgDefaultPreset = "pirate"
	mspgDefaultScale  = 1.0
	mspgDefaultExtend = 0.75
	mspgDefaultDraws  = 4
	mspgDefaultFinish = "brass"
	mspgDefaultSeed   = int64(1)
)

type mspgOptions struct {
	Preset string
	Scale  float64
	Extend float64
	Draws  int
	Finish string
	Seed   int64
}

type mspgReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Extend    float64    `json:"extend"`
	Draws     int        `json:"draws"`
	Finish    string     `json:"finish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mspgResult struct {
	clikit.Result
	mspgReport
}

func mspgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		extend  float64
		draws   int
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mspgDefaultPreset, "spyglass `style`: pirate, stand, binoculars, lookout, steampunk, or cased")
	fs.Float64Var(&scale, "scale", mspgDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.Float64Var(&extend, "extend", mspgDefaultExtend, "telescoping draw extension `factor` (0..1)")
	fs.IntVar(&draws, "draws", mspgDefaultDraws, "number of telescoping brass draw `tubes` (2..4)")
	fs.StringVar(&finish, "finish", mspgDefaultFinish, "metal `finish`: brass, aged, chrome, black, or steampunk")
	fs.Int64Var(&seed, "seed", mspgDefaultSeed, "deterministic PRNG `seed` for subtle ornament variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh spyglass takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh spyglass needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "pirate", "stand", "binoculars", "lookout", "steampunk", "cased":
		default:
			return clikit.Usagef("-style must be pirate, stand, binoculars, lookout, steampunk, or cased, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(extend) || math.IsInf(extend, 0) || extend < 0 || extend > 1 {
			return clikit.Usagef("-extend must be in [0, 1], got %v", extend)
		}
		if draws < 2 || draws > 4 {
			return clikit.Usagef("-draws must be in [2, 4], got %d", draws)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "brass", "aged", "chrome", "black", "steampunk":
		default:
			return clikit.Usagef("-finish must be brass, aged, chrome, black, or steampunk, got %q", finish)
		}

		opts := mspgOptions{
			Preset: preset,
			Scale:  scale,
			Extend: extend,
			Draws:  draws,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mspgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mspgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshspyglass"},
			mspgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, draws=%d, extend=%.2f, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Draws, rep.Extend, rep.Scale,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mspgRNG struct {
	state uint64
}

func mspgNewRNG(seed int64) *mspgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mspgRNG{state: s}
}

func (r *mspgRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mspgRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mspgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material palette & scene assembly
// -----------------------------------------------------------------------------

type mspgMaterials struct {
	metal     scenemodel.Material
	accent    scenemodel.Material
	leather   scenemodel.Material
	lens      scenemodel.Material
	wood      scenemodel.Material
	velvet    scenemodel.Material
	parchment scenemodel.Material
}

func mspgMakeMaterials(preset, finish string, rng *mspgRNG) mspgMaterials {
	// Primary metal driven by -finish.
	var metalRGB [3]float32
	var metalMetallic, metalRough float32
	var accentRGB [3]float32
	var accentMetallic, accentRough float32

	switch finish {
	case "aged":
		metalRGB = [3]float32{0.34, 0.25, 0.11}
		metalMetallic, metalRough = 0.86, 0.42
		accentRGB = [3]float32{0.18, 0.14, 0.08}
		accentMetallic, accentRough = 0.78, 0.52
	case "chrome":
		metalRGB = [3]float32{0.82, 0.85, 0.88}
		metalMetallic, metalRough = 0.96, 0.14
		accentRGB = [3]float32{0.12, 0.14, 0.16}
		accentMetallic, accentRough = 0.80, 0.46
	case "black":
		metalRGB = [3]float32{0.07, 0.08, 0.09}
		metalMetallic, metalRough = 0.82, 0.36
		accentRGB = [3]float32{0.36, 0.28, 0.14}
		accentMetallic, accentRough = 0.88, 0.30
	case "steampunk":
		metalRGB = [3]float32{0.62, 0.38, 0.14}
		metalMetallic, metalRough = 0.92, 0.24
		accentRGB = [3]float32{0.58, 0.22, 0.10}
		accentMetallic, accentRough = 0.90, 0.28
	default: // "brass"
		metalRGB = [3]float32{0.68, 0.49, 0.16}
		metalMetallic, metalRough = 0.94, 0.20
		accentRGB = [3]float32{0.42, 0.29, 0.10}
		accentMetallic, accentRough = 0.88, 0.32
	}

	if preset == "lookout" && finish == "brass" {
		// Scenic lookout coin-op pedestal uses cast iron column accent with polished metal head.
		accentRGB = [3]float32{0.09, 0.11, 0.12}
		accentMetallic, accentRough = 0.72, 0.54
	}
	if preset == "steampunk" {
		accentRGB = [3]float32{0.60, 0.24, 0.11}
		accentMetallic, accentRough = 0.90, 0.26
	}

	// Subtle seed-driven warmth shift on leather.
	leatherShift := float32(rng.rangeF(-0.015, 0.015))
	leatherRGB := [3]float32{
		mspgClampF32(0.16+leatherShift, 0.08, 0.28),
		mspgClampF32(0.08+leatherShift*0.5, 0.04, 0.16),
		mspgClampF32(0.04, 0.02, 0.10),
	}
	if preset == "lookout" {
		// Dark rubberized eyecups for coin-op lookout binoculars.
		leatherRGB = [3]float32{0.05, 0.05, 0.06}
	}

	lensRGB := [3]float32{0.08, 0.28, 0.42}
	lensMetallic := float32(0.15)
	lensRough := float32(0.05)
	lensEmissive := math3d.Vec3{X: 0.02, Y: 0.07, Z: 0.12}
	if preset == "steampunk" || finish == "steampunk" {
		lensRGB = [3]float32{0.06, 0.48, 0.22}
		lensEmissive = math3d.Vec3{X: 0.08, Y: 0.65, Z: 0.26}
	}

	return mspgMaterials{
		metal: scenemodel.Material{
			Name:        "spyglass_metal",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: metalRGB[0], Y: metalRGB[1], Z: metalRGB[2], W: 1},
			Metallic:    metalMetallic,
			Roughness:   metalRough,
		},
		accent: scenemodel.Material{
			Name:        "spyglass_accent",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: accentRGB[0], Y: accentRGB[1], Z: accentRGB[2], W: 1},
			Metallic:    accentMetallic,
			Roughness:   accentRough,
		},
		leather: scenemodel.Material{
			Name:      "spyglass_leather",
			BaseColor: math3d.Vec4{X: leatherRGB[0], Y: leatherRGB[1], Z: leatherRGB[2], W: 1},
			Metallic:  0.04,
			Roughness: 0.72,
		},
		lens: scenemodel.Material{
			Name:      "spyglass_lens",
			BaseColor: math3d.Vec4{X: lensRGB[0], Y: lensRGB[1], Z: lensRGB[2], W: 1},
			Metallic:  lensMetallic,
			Roughness: lensRough,
			Emissive:  lensEmissive,
		},
		wood: scenemodel.Material{
			Name:      "spyglass_wood",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.06, Z: 0.03, W: 1},
			Metallic:  0.02,
			Roughness: 0.34,
		},
		velvet: scenemodel.Material{
			Name:      "spyglass_velvet",
			BaseColor: math3d.Vec4{X: 0.24, Y: 0.02, Z: 0.04, W: 1},
			Metallic:  0.0,
			Roughness: 0.90,
		},
		parchment: scenemodel.Material{
			Name:      "spyglass_parchment",
			BaseColor: math3d.Vec4{X: 0.68, Y: 0.56, Z: 0.36, W: 1},
			Metallic:  0.0,
			Roughness: 0.82,
		},
	}
}

type mspgBuckets struct {
	metal     *mspgBuilder
	accent    *mspgBuilder
	leather   *mspgBuilder
	lens      *mspgBuilder
	wood      *mspgBuilder
	velvet    *mspgBuilder
	parchment *mspgBuilder
}

func mspgNewBuckets() *mspgBuckets {
	return &mspgBuckets{
		metal:     &mspgBuilder{},
		accent:    &mspgBuilder{},
		leather:   &mspgBuilder{},
		lens:      &mspgBuilder{},
		wood:      &mspgBuilder{},
		velvet:    &mspgBuilder{},
		parchment: &mspgBuilder{},
	}
}

func (b *mspgBuckets) all() []*mspgBuilder {
	return []*mspgBuilder{b.metal, b.accent, b.leather, b.lens, b.wood, b.velvet, b.parchment}
}

func mspgBuildScene(opts mspgOptions) (*scenemodel.Built, mspgReport, error) {
	rng := mspgNewRNG(opts.Seed)
	bk := mspgNewBuckets()

	switch opts.Preset {
	case "pirate":
		mspgBuildPirate(bk, opts.Draws, opts.Extend, rng)
	case "stand":
		mspgBuildStand(bk, opts.Draws, opts.Extend, rng)
	case "binoculars":
		mspgBuildBinoculars(bk, opts.Extend, rng)
	case "lookout":
		mspgBuildLookout(bk, opts.Extend, rng)
	case "steampunk":
		mspgBuildSteampunk(bk, opts.Draws, opts.Extend, rng)
	case "cased":
		mspgBuildCased(bk, opts.Draws, opts.Extend, rng)
	default:
		return nil, mspgReport{}, fmt.Errorf("gen mesh spyglass: unsupported style %q", opts.Preset)
	}

	allBuilders := bk.all()
	bMin, _ := mspgCombinedBounds(allBuilders...)
	if math.IsInf(bMin[1], 0) {
		return nil, mspgReport{}, errors.New("gen mesh spyglass: generated empty mesh")
	}

	// Ground cleanly on Y = 0 and apply uniform scale.
	shiftY := -bMin[1]
	for _, m := range allBuilders {
		m.groundAndScale(shiftY, opts.Scale)
	}
	bMin, bMax := mspgCombinedBounds(allBuilders...)

	mats := mspgMakeMaterials(opts.Preset, opts.Finish, rng)
	type slot struct {
		b   *mspgBuilder
		mat scenemodel.Material
	}
	slots := []slot{
		{bk.metal, mats.metal},
		{bk.accent, mats.accent},
		{bk.leather, mats.leather},
		{bk.lens, mats.lens},
		{bk.wood, mats.wood},
		{bk.velvet, mats.velvet},
		{bk.parchment, mats.parchment},
	}

	var parts []scenemodel.Part
	totalVerts := 0
	totalTris := 0
	nextID := uint32(1)
	for _, s := range slots {
		if len(s.b.pos) == 0 || len(s.b.idx) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       s.b.toMesh(),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   s.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	nodeName := "spyglass_" + opts.Preset
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mspgReport{}, fmt.Errorf("gen mesh spyglass: attach node: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mspgReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Extend:    opts.Extend,
		Draws:     opts.Draws,
		Finish:    opts.Finish,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mspgCleanVec3(bMin),
		BoundsMax: mspgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mspgWriteGLB(outPath string, opts mspgOptions) (mspgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mspgReport{}, errors.New("gen mesh spyglass: output path is required")
	}

	built, rep, err := mspgBuildScene(opts)
	if err != nil {
		return mspgReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mspgReport{}, fmt.Errorf("gen mesh spyglass: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mspgReport{}, fmt.Errorf("gen mesh spyglass: mkdir: %w", err)
	}
	if err := mspgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mspgReport{}, fmt.Errorf("gen mesh spyglass: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Local optical coordinate frame helper
// -----------------------------------------------------------------------------

type mspgFrame struct {
	origin [3]float64
	right  [3]float64
	up     [3]float64
	fwd    [3]float64
}

func mspgNewFrame(origin [3]float64, pitchRad, yawRad float64) mspgFrame {
	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	cy, sy := math.Cos(yawRad), math.Sin(yawRad)
	fwd := [3]float64{sy * cp, sp, cy * cp}
	right := [3]float64{cy, 0, -sy}
	up := mspgVecNorm(mspgVecCross(fwd, right))
	return mspgFrame{
		origin: origin,
		right:  right,
		up:     up,
		fwd:    fwd,
	}
}

func (f mspgFrame) pt(lx, ly, lz float64) [3]float64 {
	p := mspgVecAdd(f.origin, mspgVecScale(f.right, lx))
	p = mspgVecAdd(p, mspgVecScale(f.up, ly))
	p = mspgVecAdd(p, mspgVecScale(f.fwd, lz))
	return p
}

func (f mspgFrame) addTube(b *mspgBuilder, z0, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	b.addCylinderBetween(f.pt(0, 0, z0), f.pt(0, 0, z1), r0, r1, segs, cap0, cap1)
}

func (f mspgFrame) addRing(b *mspgBuilder, z, majorR, minorR float64, majSegs, minSegs int) {
	b.addTorus(f.pt(0, 0, z), f.fwd, majorR, minorR, majSegs, minSegs)
}

func (f mspgFrame) addBox(b *mspgBuilder, cx, cy, cz, sx, sy, sz float64) {
	b.addOrientedBox(f.pt(cx, cy, cz), f.right, f.up, f.fwd, sx, sy, sz)
}

// -----------------------------------------------------------------------------
// Reusable telescoping spyglass tube assembly
// -----------------------------------------------------------------------------

// mspgAddSpyglassTube builds a telescoping brass-and-leather spyglass along f.fwd.
// The main leather barrel spans [0, mainLen], flared hood extends toward +Z,
// and telescoping draw tubes extend toward -Z.
func mspgAddSpyglassTube(bk *mspgBuckets, f mspgFrame, draws int, extend float64, mainR, mainLen float64, withCap bool, rng *mspgRNG) (zMin, zMax float64) {
	const segs = 24

	// Main leather-wrapped outer barrel.
	bk.leather.addCylinderBetween(f.pt(0, 0, 0), f.pt(0, 0, mainLen), mainR*1.02, mainR*1.04, segs, false, false)

	// Stitched leather seam ridge along the underside (-up).
	seamAngle := -math.Pi/2 + rng.rangeF(-0.08, 0.08)
	sx := math.Cos(seamAngle) * mainR * 1.035
	sy := math.Sin(seamAngle) * mainR * 1.035
	bk.accent.addCylinderBetween(f.pt(sx, sy, 0.01), f.pt(sx, sy, mainLen-0.01), mainR*0.045, mainR*0.045, 8, true, true)
	for i := 0; i < 6; i++ {
		zt := 0.015 + (mainLen-0.03)*float64(i)/5.0
		bk.accent.addOrientedBox(f.pt(sx, sy, zt), f.right, f.up, f.fwd, mainR*0.14, mainR*0.06, 0.004)
	}

	// Front and rear brass ferrules clamping the leather grip.
	f.addTube(bk.metal, -0.012, 0.014, mainR*1.04, mainR*1.06, segs, true, true)
	f.addRing(bk.accent, 0.014, mainR*1.06, mainR*0.06, segs, 8)
	f.addTube(bk.metal, mainLen-0.012, mainLen+0.018, mainR*1.06, mainR*1.09, segs, true, true)
	f.addRing(bk.accent, mainLen-0.012, mainR*1.065, mainR*0.06, segs, 8)

	// Flared objective sunshade hood (+Z).
	hoodStart := mainLen + 0.018
	hoodEnd := hoodStart + mainLen*0.36
	hoodR := mainR * 1.24
	f.addTube(bk.metal, hoodStart, hoodEnd, mainR*1.09, hoodR, segs, false, false)
	f.addRing(bk.metal, hoodEnd, hoodR, mainR*0.08, segs, 10)
	// Inner dark baffle ring inside hood.
	f.addTube(bk.accent, hoodStart, hoodEnd-0.004, mainR*1.01, hoodR*0.92, segs, false, false)

	// Coated objective glass lens recessed inside the hood.
	lensZ := hoodStart + (hoodEnd-hoodStart)*0.22
	f.addTube(bk.lens, lensZ-0.004, lensZ+0.005, mainR*0.97, mainR*0.97, segs, true, true)
	bk.lens.addEllipsoid(f.pt(0, 0, lensZ+0.004), mainR*0.92, mainR*0.92, mainR*0.18, 16, 8)

	// Optional hinged brass dust cap flipped open at top of the sunshade hood.
	zMax = hoodEnd + mainR*0.08
	if withCap {
		hingePos := f.pt(0, hoodR*1.02, hoodEnd-0.006)
		bk.accent.addOrientedBox(hingePos, f.right, f.up, f.fwd, mainR*0.34, mainR*0.14, mainR*0.18)
		capCenter := f.pt(0, hoodR*1.65, hoodEnd-mainR*0.62)
		capFrame := mspgNewFrame(capCenter, math.Pi*0.38, 0)
		// Align cap relative to optical frame by building disk directly in optical frame coordinates.
		c0 := f.pt(0, hoodR*1.48, hoodEnd-mainR*0.42)
		c1 := f.pt(0, hoodR*1.58, hoodEnd-mainR*0.56)
		_ = capFrame
		bk.metal.addCylinderBetween(c0, c1, hoodR*0.95, hoodR*0.92, segs, true, true)
		bk.accent.addCylinderBetween(c1, f.pt(0, hoodR*1.64, hoodEnd-mainR*0.64), mainR*0.18, mainR*0.12, 12, true, true)
	}

	// Telescoping brass draw tubes extending toward -Z.
	drawCursor := -0.012
	baseDrawLen := mainLen * (0.14 + 0.56*extend)
	r := mainR * 0.90
	for i := 0; i < draws; i++ {
		segLen := baseDrawLen * (1.0 - 0.08*float64(i))
		nextZ := drawCursor - segLen
		f.addTube(bk.metal, nextZ, drawCursor+0.008, r*0.97, r, segs, true, false)
		// Stop collar ring at draw junction.
		f.addRing(bk.accent, drawCursor-0.004, r*1.04, mainR*0.055, segs, 8)
		// Decorative engraved band near rear of draw tube.
		f.addRing(bk.metal, nextZ+0.008, r*1.01, mainR*0.035, segs, 8)
		drawCursor = nextZ
		r *= 0.85
	}

	// Tapered brass eyepiece cup + recessed eyepiece glass lens + dust shutter tab.
	eyeEnd := drawCursor - mainLen*0.16
	f.addTube(bk.metal, eyeEnd, drawCursor, r*1.16, r*1.02, segs, true, true)
	f.addRing(bk.accent, eyeEnd, r*1.12, mainR*0.06, segs, 8)
	f.addTube(bk.lens, eyeEnd-0.003, eyeEnd+0.004, r*0.72, r*0.72, 16, true, true)
	// Eyepiece sliding dust shutter tab.
	f.addBox(bk.accent, r*0.55, 0, eyeEnd-0.005, r*0.65, r*0.26, 0.004)

	zMin = eyeEnd - 0.008
	return zMin, zMax
}

// -----------------------------------------------------------------------------
// Preset 1: Pirate telescoping spyglass
// -----------------------------------------------------------------------------

func mspgBuildPirate(bk *mspgBuckets, draws int, extend float64, rng *mspgRNG) {
	yaw := rng.rangeF(-0.04, 0.04)
	f := mspgNewFrame([3]float64{0, 0.04, 0}, 0, yaw)
	mspgAddSpyglassTube(bk, f, draws, extend, 0.032, 0.19, true, rng)
}

// -----------------------------------------------------------------------------
// Preset 2: Stand (naval brass spyglass on mahogany tripod & brass gimbal)
// -----------------------------------------------------------------------------

func mspgBuildStand(bk *mspgBuckets, draws int, extend float64, rng *mspgRNG) {
	const (
		hubY      = 0.34
		footR     = 0.21
		spreaderY = 0.16
		pivotY    = 0.46
	)

	// Central brass tripod hub and vertical pillar.
	bk.metal.addCylinderBetween([3]float64{0, hubY - 0.02, 0}, [3]float64{0, hubY + 0.03, 0}, 0.034, 0.030, 18, true, true)
	bk.accent.addTorus([3]float64{0, hubY + 0.025, 0}, [3]float64{0, 1, 0}, 0.031, 0.005, 18, 8)
	bk.metal.addCylinderBetween([3]float64{0, hubY + 0.03, 0}, [3]float64{0, pivotY - 0.06, 0}, 0.015, 0.014, 16, true, true)

	// Three splayed mahogany legs with brass feet and central spreader arms.
	bk.accent.addCylinderBetween([3]float64{0, spreaderY - 0.01, 0}, [3]float64{0, spreaderY + 0.01, 0}, 0.020, 0.020, 14, true, true)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		top := [3]float64{ca * 0.024, hubY - 0.005, sa * 0.024}
		foot := [3]float64{ca * footR, 0.016, sa * footR}
		tip := [3]float64{ca * (footR + 0.006), 0.0, sa * (footR + 0.006)}

		bk.wood.addCylinderBetween(foot, top, 0.011, 0.015, 12, true, true)
		bk.metal.addCylinderBetween(tip, foot, 0.009, 0.012, 12, true, true)
		bk.accent.addTorus(top, [3]float64{ca, 0, sa}, 0.015, 0.004, 12, 6)

		// Spreader strut from center ring to leg midpoint.
		mid := mspgVecLerp(foot, top, 0.48)
		bk.accent.addCylinderBetween([3]float64{0, spreaderY, 0}, mid, 0.005, 0.005, 8, true, true)
	}

	// Brass U-shaped gimbal yoke rising to pivotY.
	yokeBase := pivotY - 0.06
	yokeHalfW := 0.044
	bk.metal.addOrientedBox([3]float64{0, yokeBase, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, yokeHalfW*2.2, 0.014, 0.022)
	for _, sx := range []float64{-yokeHalfW, yokeHalfW} {
		bk.metal.addCylinderBetween([3]float64{sx, yokeBase, 0}, [3]float64{sx, pivotY + 0.008, 0}, 0.008, 0.007, 12, true, true)
		// Trunnion thumbscrew knobs.
		knobOuter := sx + mspgSign(sx)*0.018
		bk.accent.addCylinderBetween([3]float64{sx, pivotY, 0}, [3]float64{knobOuter, pivotY, 0}, 0.005, 0.005, 10, true, true)
		bk.accent.addCylinderBetween([3]float64{knobOuter, pivotY, 0}, [3]float64{knobOuter + mspgSign(sx)*0.008, pivotY, 0}, 0.012, 0.012, 12, true, true)
	}

	// Gimbal cradle clamp ring and pitched spyglass tube.
	pitch := (16.0 + rng.rangeF(-3.0, 4.0)) * math.Pi / 180.0
	f := mspgNewFrame([3]float64{0, pivotY, 0}, pitch, 0)
	// Shift barrel so main tube balances over pivot.
	tubeOrigin := f.pt(0, 0, -0.07)
	tubeFrame := mspgNewFrame(tubeOrigin, pitch, 0)
	mspgAddSpyglassTube(bk, tubeFrame, draws, extend, 0.030, 0.18, false, rng)

	// Split brass clamp collar around the main barrel at the pivot.
	f.addRing(bk.metal, 0, 0.0335, 0.006, 20, 8)
}

// -----------------------------------------------------------------------------
// Preset 3: Victorian brass-and-leather field binoculars
// -----------------------------------------------------------------------------

func mspgBuildBinoculars(bk *mspgBuckets, extend float64, rng *mspgRNG) {
	const (
		segs       = 22
		halfSep    = 0.044
		barrelLen  = 0.115
		objR       = 0.031
		rearR      = 0.022
		focusShift = 0.028
	)
	ext := 0.006 + focusShift*extend
	yCenter := objR + 0.006

	for _, side := range []float64{-1, 1} {
		cx := side * halfSep
		f := mspgNewFrame([3]float64{cx, yCenter, 0}, 0, 0)

		// Main leather-wrapped tapered barrel.
		f.addTube(bk.leather, 0.012, barrelLen-0.014, rearR*1.05, objR*0.97, segs, false, false)

		// Front flared brass objective bell and hood.
		f.addTube(bk.metal, barrelLen-0.014, barrelLen+0.022, objR*0.98, objR*1.12, segs, true, true)
		f.addRing(bk.accent, barrelLen-0.014, objR*0.99, 0.0028, segs, 8)
		f.addRing(bk.metal, barrelLen+0.022, objR*1.10, 0.0032, segs, 8)

		// Recessed coated objective lens.
		f.addTube(bk.lens, barrelLen+0.008, barrelLen+0.014, objR*0.94, objR*0.94, segs, true, true)
		bk.lens.addEllipsoid(f.pt(0, 0, barrelLen+0.013), objR*0.90, objR*0.90, 0.005, 14, 8)

		// Rear brass collar + extending eyepiece draw tube + flared eyecup.
		f.addTube(bk.metal, 0, 0.014, rearR*1.08, rearR*1.08, segs, true, true)
		f.addRing(bk.accent, 0.014, rearR*1.08, 0.0026, segs, 8)
		f.addTube(bk.metal, -ext, 0.004, rearR*0.78, rearR*0.80, segs, true, false)
		f.addTube(bk.accent, -ext-0.018, -ext+0.002, rearR*0.98, rearR*0.80, segs, true, true)
		f.addTube(bk.lens, -ext-0.014, -ext-0.008, rearR*0.64, rearR*0.64, 16, true, true)

		// Outer shoulder strap lug.
		lugX := cx + side*(objR*0.94)
		bk.accent.addTorus([3]float64{lugX, yCenter, 0.048}, [3]float64{0, 1, 0}, 0.007, 0.0022, 12, 6)
	}

	// Central hinged bridge bars and focus wheel assembly.
	bk.metal.addOrientedBox([3]float64{0, yCenter, 0.016}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, halfSep*2.0, 0.012, 0.014)
	bk.metal.addOrientedBox([3]float64{0, yCenter, barrelLen - 0.016}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, halfSep*2.0, 0.013, 0.016)
	// Rear eyepiece yoke bar moving with focus extension.
	bk.metal.addOrientedBox([3]float64{0, yCenter, -ext + 0.002}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, halfSep*1.95, 0.009, 0.008)

	// Central threaded focus rod and ribbed focus thumbwheel.
	bk.accent.addCylinderBetween([3]float64{0, yCenter, -ext}, [3]float64{0, yCenter, barrelLen - 0.01}, 0.007, 0.007, 14, true, true)
	wheelZ := 0.056 + rng.rangeF(-0.004, 0.004)
	bk.metal.addCylinderBetween([3]float64{0, yCenter, wheelZ - 0.013}, [3]float64{0, yCenter, wheelZ + 0.013}, 0.015, 0.015, 18, true, true)
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2.0 * math.Pi / 12.0
		rx := math.Cos(ang) * 0.015
		ry := yCenter + math.Sin(ang)*0.015
		bk.accent.addCylinderBetween([3]float64{rx, ry, wheelZ - 0.012}, [3]float64{rx, ry, wheelZ + 0.012}, 0.0018, 0.0018, 6, true, true)
	}

	// Curved leather neck strap looping behind the binoculars and resting on the ground.
	const strapSegs = 20
	strapPts := make([][3]float64, strapSegs+1)
	for i := 0; i <= strapSegs; i++ {
		t := float64(i) / float64(strapSegs)
		ang := math.Pi * t // 0 -> left lug, pi -> right lug
		x := -math.Cos(ang) * (halfSep + objR*0.95 + 0.045*math.Sin(ang))
		z := 0.048 - 0.165*math.Sin(ang)
		y := yCenter*(1.0-math.Sin(ang)) + 0.005*math.Sin(ang)
		strapPts[i] = [3]float64{x, y, z}
	}
	for i := 0; i < strapSegs; i++ {
		bk.leather.addCylinderBetween(strapPts[i], strapPts[i+1], 0.0045, 0.0045, 8, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: Scenic overlook coin-operated pedestal viewing binoculars
// -----------------------------------------------------------------------------

func mspgBuildLookout(bk *mspgBuckets, extend float64, rng *mspgRNG) {
	const (
		colH  = 1.18
		headY = 1.38
		segs  = 24
	)

	// Cast-iron circular base flange with anchor bolts resting on Y = 0.
	bk.accent.addCylinderBetween([3]float64{0, 0, 0}, [3]float64{0, 0.035, 0}, 0.24, 0.22, segs, true, true)
	bk.accent.addCylinderBetween([3]float64{0, 0.035, 0}, [3]float64{0, 0.14, 0}, 0.14, 0.085, segs, true, true)
	for i := 0; i < 6; i++ {
		ang := float64(i) * 2.0 * math.Pi / 6.0
		bx := math.Cos(ang) * 0.19
		bz := math.Sin(ang) * 0.19
		bk.metal.addCylinderBetween([3]float64{bx, 0.032, bz}, [3]float64{bx, 0.052, bz}, 0.011, 0.011, 6, true, true)
	}

	// Child step plate projecting toward viewer (-Z).
	bk.accent.addOrientedBox([3]float64{0, 0.16, -0.22}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.34, 0.024, 0.18)
	bk.accent.addCylinderBetween([3]float64{0, 0.08, -0.06}, [3]float64{0, 0.15, -0.22}, 0.024, 0.022, 10, true, true)
	// Tread ribs on step plate.
	for i := -2; i <= 2; i++ {
		bk.metal.addOrientedBox([3]float64{0, 0.174, -0.22 + float64(i)*0.032}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.29, 0.005, 0.008)
	}

	// Fluted cast-iron pedestal column with decorative collars.
	bk.accent.addCylinderBetween([3]float64{0, 0.14, 0}, [3]float64{0, colH, 0}, 0.072, 0.056, segs, true, true)
	bk.metal.addTorus([3]float64{0, 0.14, 0}, [3]float64{0, 1, 0}, 0.076, 0.012, segs, 8)
	bk.metal.addTorus([3]float64{0, colH - 0.02, 0}, [3]float64{0, 1, 0}, 0.062, 0.012, segs, 8)

	// Swivel neck & coin-mechanism housing box.
	bk.metal.addCylinderBetween([3]float64{0, colH, 0}, [3]float64{0, headY - 0.08, 0}, 0.048, 0.044, 20, true, true)
	bk.metal.addOrientedBox([3]float64{0, colH - 0.16, -0.068}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.12, 0.18, 0.075)
	// Coin slot bezel & coin return cup.
	bk.accent.addOrientedBox([3]float64{0, colH - 0.11, -0.108}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.036, 0.042, 0.012)
	bk.accent.addOrientedBox([3]float64{0, colH - 0.21, -0.108}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.044, 0.030, 0.018)

	// Twin-barrel scenic viewing head tilted slightly upward.
	pitch := (6.0 + rng.rangeF(-3.0, 5.0)) * math.Pi / 180.0
	hf := mspgNewFrame([3]float64{0, headY, 0}, pitch, 0)

	// Heavy sculpted binocular casing body.
	hf.addBox(bk.metal, 0, 0, 0, 0.24, 0.11, 0.22)
	bk.metal.addEllipsoid(hf.pt(0, 0.01, -0.04), 0.125, 0.068, 0.12, 18, 10)

	// Twin front viewing barrels extending with -extend.
	barrelExtra := 0.04 + 0.09*extend
	for _, side := range []float64{-1, 1} {
		bx := side * 0.056
		bf := mspgNewFrame(hf.pt(bx, 0.005, 0.08), pitch, 0)
		bf.addTube(bk.metal, 0, 0.12+barrelExtra, 0.044, 0.050, 20, true, true)
		bf.addRing(bk.accent, 0.12+barrelExtra, 0.050, 0.005, 20, 8)
		bf.addTube(bk.lens, 0.10+barrelExtra, 0.112+barrelExtra, 0.042, 0.042, 18, true, true)

		// Rear rubberized eyecups & eyepiece lenses.
		ef := mspgNewFrame(hf.pt(bx, 0.005, -0.11), pitch, 0)
		ef.addTube(bk.leather, -0.042, 0.01, 0.032, 0.026, 18, true, true)
		ef.addTube(bk.lens, -0.022, -0.014, 0.020, 0.020, 14, true, true)

		// Curved chrome grab handles on each side of the viewing head.
		hTop := hf.pt(side*0.135, 0.01, -0.05)
		hMid := hf.pt(side*0.175, -0.03, -0.07)
		hBot := hf.pt(side*0.120, -0.08, -0.05)
		bk.metal.addCylinderBetween(hTop, hMid, 0.011, 0.011, 10, true, true)
		bk.metal.addCylinderBetween(hMid, hBot, 0.011, 0.011, 10, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Steampunk ornate clockwork monocular scope
// -----------------------------------------------------------------------------

func mspgBuildSteampunk(bk *mspgBuckets, draws int, extend float64, rng *mspgRNG) {
	const segs = 24
	f := mspgNewFrame([3]float64{0, 0.06, 0}, 0, 0)

	// Base telescoping spyglass core.
	zMin, zMax := mspgAddSpyglassTube(bk, f, draws, extend, 0.034, 0.21, false, rng)
	_ = zMin

	// Riveted copper straps & side pressure conduit pipes along main barrel.
	for _, zPos := range []float64{0.04, 0.105, 0.17} {
		f.addRing(bk.accent, zPos, 0.037, 0.0042, segs, 8)
		for i := 0; i < 8; i++ {
			ang := float64(i) * 2.0 * math.Pi / 8.0
			rx := math.Cos(ang) * 0.040
			ry := math.Sin(ang) * 0.040
			bk.metal.addEllipsoid(f.pt(rx, ry, zPos), 0.0032, 0.0032, 0.0032, 8, 6)
		}
	}
	// Dual copper steam/optical conduits on left side (-X).
	bk.accent.addCylinderBetween(f.pt(-0.044, 0.010, 0.015), f.pt(-0.044, 0.010, 0.215), 0.0055, 0.0055, 10, true, true)
	bk.accent.addCylinderBetween(f.pt(-0.044, -0.010, 0.025), f.pt(-0.044, -0.010, 0.195), 0.0045, 0.0045, 10, true, true)

	// Rotating multi-lens turret wheel mounted off-axis at the front (+Z).
	turretPivot := f.pt(0.034, 0.014, zMax+0.010)
	bk.metal.addCylinderBetween(f.pt(0.034, 0.014, zMax-0.014), f.pt(0.034, 0.014, zMax+0.020), 0.008, 0.008, 12, true, true)
	bk.metal.addTorus(turretPivot, f.fwd, 0.056, 0.0055, 24, 8)
	turretPhase := rng.rangeF(0, math.Pi/2)
	for i := 0; i < 4; i++ {
		ang := turretPhase + float64(i)*math.Pi/2.0
		lx := 0.034 + math.Cos(ang)*0.036
		ly := 0.014 + math.Sin(ang)*0.036
		lensCenter := f.pt(lx, ly, zMax+0.010)
		// Spoke from turret pivot to lens bezel.
		bk.accent.addCylinderBetween(turretPivot, lensCenter, 0.004, 0.004, 8, true, true)
		// Brass bezel ring + glowing emerald filter lens.
		bk.metal.addTorus(lensCenter, f.fwd, 0.017, 0.0035, 16, 8)
		bk.lens.addCylinderBetween(f.pt(lx, ly, zMax+0.007), f.pt(lx, ly, zMax+0.013), 0.015, 0.015, 16, true, true)
	}

	// Side-mounted toothed copper focus gear (+X) & rack rail.
	gearCenter := f.pt(0.048, 0.0, 0.11)
	gearAxis := f.right
	bk.accent.addCylinderBetween(f.pt(0.034, 0, 0.11), f.pt(0.058, 0, 0.11), 0.006, 0.006, 10, true, true)
	bk.accent.addCylinderBetween(f.pt(0.044, 0, 0.11), f.pt(0.052, 0, 0.11), 0.026, 0.026, 20, true, true)
	bk.metal.addTorus(gearCenter, gearAxis, 0.022, 0.004, 20, 8)
	const teeth = 14
	for i := 0; i < teeth; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(teeth)
		ty := math.Cos(ang) * 0.029
		tz := 0.11 + math.Sin(ang)*0.029
		bk.accent.addOrientedBox(f.pt(0.048, ty, tz), f.right, f.up, f.fwd, 0.007, 0.005, 0.005)
	}
	// Focus rack bar along the barrel.
	f.addBox(bk.metal, 0.040, -0.028, 0.11, 0.008, 0.006, 0.15)

	// Top miniature arcane sighting scope.
	bk.metal.addCylinderBetween(f.pt(0, 0.034, 0.06), f.pt(0, 0.058, 0.06), 0.005, 0.005, 8, true, true)
	bk.metal.addCylinderBetween(f.pt(0, 0.034, 0.16), f.pt(0, 0.058, 0.16), 0.005, 0.005, 8, true, true)
	sf := mspgNewFrame(f.pt(0, 0.064, 0.03), 0, 0)
	sf.addTube(bk.metal, 0, 0.16, 0.011, 0.014, 16, true, true)
	sf.addRing(bk.accent, 0.16, 0.014, 0.0025, 16, 8)
	sf.addTube(bk.lens, 0.156, 0.162, 0.011, 0.011, 14, true, true)
}

// -----------------------------------------------------------------------------
// Preset 6: Cased (collapsed spyglass in velvet-lined mahogany box + rolled map)
// -----------------------------------------------------------------------------

func mspgBuildCased(bk *mspgBuckets, draws int, extend float64, rng *mspgRNG) {
	const (
		boxW   = 0.44
		boxD   = 0.24
		boxH   = 0.088
		wallT  = 0.016
		floorT = 0.014
		lidH   = 0.026
	)

	// Mahogany base floor and four mitered walls grounded on Y = 0.
	bk.wood.addOrientedBox([3]float64{0, floorT * 0.5, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, boxW, floorT, boxD)
	// Front and back walls (-Z is front, +Z is hinged rear).
	bk.wood.addOrientedBox([3]float64{0, boxH * 0.5, -boxD*0.5 + wallT*0.5}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, boxW, boxH, wallT)
	bk.wood.addOrientedBox([3]float64{0, boxH * 0.5, boxD*0.5 - wallT*0.5}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, boxW, boxH, wallT)
	// Left and right walls.
	bk.wood.addOrientedBox([3]float64{-boxW*0.5 + wallT*0.5, boxH * 0.5, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, wallT, boxH, boxD-2*wallT)
	bk.wood.addOrientedBox([3]float64{boxW*0.5 - wallT*0.5, boxH * 0.5, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, wallT, boxH, boxD-2*wallT)

	// Plush velvet bed lining and central bay divider.
	innerW := boxW - 2*wallT
	innerD := boxD - 2*wallT
	bk.velvet.addOrientedBox([3]float64{0, floorT + 0.010, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, innerW, 0.020, innerD)
	bk.velvet.addOrientedBox([3]float64{0, floorT + 0.028, 0.008}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, innerW, 0.026, 0.018)

	// Brass corner protectors, front clasp, and rear hinges.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bk.metal.addOrientedBox([3]float64{sx * (boxW*0.5 - 0.008), boxH - 0.012, sz * (boxD*0.5 - 0.008)}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.022, 0.024, 0.022)
		}
		// Rear hinges along +Z.
		bk.accent.addOrientedBox([3]float64{sx * 0.13, boxH, boxD*0.5 + 0.003}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.036, 0.018, 0.010)
	}
	// Front brass lock plate & keyhole escutcheon.
	bk.metal.addOrientedBox([3]float64{0, boxH - 0.024, -boxD*0.5 - 0.003}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.048, 0.034, 0.008)
	bk.accent.addCylinderBetween([3]float64{0, boxH - 0.024, -boxD*0.5 - 0.008}, [3]float64{0, boxH - 0.024, -boxD*0.5 - 0.002}, 0.005, 0.005, 10, true, true)

	// Open hinged mahogany lid propped at ~98 degrees at the rear edge (+Z, boxH).
	lidAngle := (96.0 + rng.rangeF(-4.0, 5.0)) * math.Pi / 180.0
	hinge := [3]float64{0, boxH, boxD * 0.5}
	// Local frame for open lid: +up goes along lid depth, +fwd goes into lid thickness.
	sL, cL := math.Sin(lidAngle), math.Cos(lidAngle)
	lidDepthAxis := [3]float64{0, sL, -cL}
	lidThickAxis := [3]float64{0, cL, sL}
	lidRight := [3]float64{1, 0, 0}

	lidCenter := mspgVecAdd(hinge, mspgVecScale(lidDepthAxis, boxD*0.5))
	lidCenter = mspgVecAdd(lidCenter, mspgVecScale(lidThickAxis, lidH*0.5))
	bk.wood.addOrientedBox(lidCenter, lidRight, lidThickAxis, lidDepthAxis, boxW, lidH, boxD)

	// Velvet lining inset on inner face of the open lid.
	velCenter := mspgVecAdd(hinge, mspgVecScale(lidDepthAxis, boxD*0.5))
	velCenter = mspgVecAdd(velCenter, mspgVecScale(lidThickAxis, 0.006))
	bk.velvet.addOrientedBox(velCenter, lidRight, lidThickAxis, lidDepthAxis, innerW-0.01, 0.008, innerD-0.01)

	// Brass lid stay arm on the right side.
	stayA := [3]float64{boxW*0.5 - wallT - 0.004, boxH - 0.015, boxD*0.5 - 0.075}
	stayB := mspgVecAdd(hinge, mspgVecScale(lidDepthAxis, 0.085))
	stayB[0] = boxW*0.5 - wallT - 0.004
	bk.accent.addCylinderBetween(stayA, stayB, 0.003, 0.003, 8, true, true)

	// Collapsed spyglass nestled horizontally along X in the front velvet bay (-Z).
	// Scale extension down so it fits snugly inside the mahogany case.
	casedExtend := extend * 0.25
	spyOrigin := [3]float64{-0.03, floorT + 0.048, -0.052}
	spyFrame := mspgNewFrame(spyOrigin, 0, math.Pi/2)
	mspgAddSpyglassTube(bk, spyFrame, draws, casedExtend, 0.025, 0.145, false, rng)

	// Rolled nautical parchment map resting in the rear velvet bay (+Z).
	mapY := floorT + 0.044
	mapZ := 0.062
	mapX0 := -0.155
	mapX1 := 0.155
	bk.parchment.addCylinderBetween([3]float64{mapX0, mapY, mapZ}, [3]float64{mapX1, mapY, mapZ}, 0.021, 0.020, 20, true, true)
	// Inner spiral hollow suggestion at map ends.
	bk.accent.addCylinderBetween([3]float64{mapX0 - 0.001, mapY, mapZ}, [3]float64{mapX0 + 0.003, mapY, mapZ}, 0.009, 0.009, 12, true, true)
	bk.accent.addCylinderBetween([3]float64{mapX1 - 0.003, mapY, mapZ}, [3]float64{mapX1 + 0.001, mapY, mapZ}, 0.009, 0.009, 12, true, true)
	// Leather ribbon band tying the rolled map.
	bk.leather.addTorus([3]float64{0, mapY, mapZ}, [3]float64{1, 0, 0}, 0.0215, 0.0035, 18, 8)
}

// -----------------------------------------------------------------------------
// Procedural mesh builder primitives
// -----------------------------------------------------------------------------

type mspgBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mspgBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	n = mspgVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mspgBuilder) addTri(i0, i1, i2 uint32) {
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mspgBuilder) addCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mspgVecSub(p1, p0)
	length := mspgVecLen(axis)
	if length < 1e-7 {
		return
	}
	dir := mspgVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mspgVecDot(dir, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mspgVecNorm(mspgVecCross(ref, dir))
	vAxis := mspgVecNorm(mspgVecCross(dir, uAxis))

	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := mspgVecAdd(mspgVecScale(uAxis, ct), mspgVecScale(vAxis, st))
		n := mspgVecNorm(mspgVecAdd(rad, mspgVecScale(dir, slope)))
		ring0[i] = b.addVert(mspgVecAdd(p0, mspgVecScale(rad, r0)), n, u, 0)
		ring1[i] = b.addVert(mspgVecAdd(p1, mspgVecScale(rad, r1)), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		b.addTri(ring0[i], ring0[i+1], ring1[i+1])
		b.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		nCap := mspgVecScale(dir, -1)
		c := b.addVert(p0, nCap, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			rad := mspgVecAdd(mspgVecScale(uAxis, ct), mspgVecScale(vAxis, st))
			capRing[i] = b.addVert(mspgVecAdd(p0, mspgVecScale(rad, r0)), nCap, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			b.addTri(c, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		nCap := dir
		c := b.addVert(p1, nCap, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			rad := mspgVecAdd(mspgVecScale(uAxis, ct), mspgVecScale(vAxis, st))
			capRing[i] = b.addVert(mspgVecAdd(p1, mspgVecScale(rad, r1)), nCap, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			b.addTri(c, capRing[i], capRing[i+1])
		}
	}
}

func (b *mspgBuilder) addOrientedBox(center, right, up, fwd [3]float64, sx, sy, sz float64) {
	rx := mspgVecScale(right, sx*0.5)
	uy := mspgVecScale(up, sy*0.5)
	fz := mspgVecScale(fwd, sz*0.5)

	addFace := func(n, a, bVec, c, d [3]float64) {
		v0 := b.addVert(a, n, 0, 0)
		v1 := b.addVert(bVec, n, 1, 0)
		v2 := b.addVert(c, n, 1, 1)
		v3 := b.addVert(d, n, 0, 1)
		b.addTri(v0, v1, v2)
		b.addTri(v0, v2, v3)
	}

	p := func(sr, su, sf float64) [3]float64 {
		q := mspgVecAdd(center, mspgVecScale(rx, sr))
		q = mspgVecAdd(q, mspgVecScale(uy, su))
		return mspgVecAdd(q, mspgVecScale(fz, sf))
	}

	// +fwd, -fwd, +right, -right, +up, -up
	addFace(fwd, p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1))
	addFace(mspgVecScale(fwd, -1), p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1))
	addFace(right, p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1))
	addFace(mspgVecScale(right, -1), p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1))
	addFace(up, p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1))
	addFace(mspgVecScale(up, -1), p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1))
}

func (b *mspgBuilder) addEllipsoid(center [3]float64, rx, ry, rz float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	grid := make([][]uint32, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := u * 2.0 * math.Pi
			ct, stt := math.Cos(theta), math.Sin(theta)
			dx := sp * ct
			dy := cp
			dz := sp * stt
			p := [3]float64{center[0] + rx*dx, center[1] + ry*dy, center[2] + rz*dz}
			n := [3]float64{dx / rx, dy / ry, dz / rz}
			row[sl] = b.addVert(p, n, u, 1.0-v)
		}
		grid[st] = row
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			v00 := grid[st][sl]
			v10 := grid[st][sl+1]
			v01 := grid[st+1][sl]
			v11 := grid[st+1][sl+1]
			if st > 0 {
				b.addTri(v00, v10, v01)
			}
			if st < stacks-1 {
				b.addTri(v10, v11, v01)
			}
		}
	}
}

func (b *mspgBuilder) addTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	axis = mspgVecNorm(axis)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mspgVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mspgVecNorm(mspgVecCross(ref, axis))
	vAxis := mspgVecNorm(mspgVecCross(axis, uAxis))

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		radial := mspgVecAdd(mspgVecScale(uAxis, math.Cos(theta)), mspgVecScale(vAxis, math.Sin(theta)))
		ringCenter := mspgVecAdd(center, mspgVecScale(radial, majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			n := mspgVecAdd(mspgVecScale(radial, math.Cos(phi)), mspgVecScale(axis, math.Sin(phi)))
			p := mspgVecAdd(ringCenter, mspgVecScale(n, minorR))
			row[j] = b.addVert(p, n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			v00 := grid[i][j]
			v10 := grid[i+1][j]
			v01 := grid[i][j+1]
			v11 := grid[i+1][j+1]
			b.addTri(v00, v10, v11)
			b.addTri(v00, v11, v01)
		}
	}
}

func (b *mspgBuilder) groundAndScale(shiftY, scale float64) {
	s := float32(scale)
	dy := float32(shiftY)
	for i := range b.pos {
		b.pos[i].X *= s
		b.pos[i].Y = (b.pos[i].Y + dy) * s
		b.pos[i].Z *= s
	}
}

func (b *mspgBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.FaceOutward(b.pos, b.nrm, b.idx),
	})
}

// -----------------------------------------------------------------------------
// Math & file helpers
// -----------------------------------------------------------------------------

func mspgVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mspgVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mspgVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mspgVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mspgVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mspgVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mspgVecNorm(a [3]float64) [3]float64 {
	l := mspgVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mspgVecLerp(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mspgSign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func mspgClampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mspgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mspgCombinedBounds(builders ...*mspgBuilder) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, b := range builders {
		for _, p := range b.pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	return bMin, bMax
}

func mspgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshspyglass-*.tmp")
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
