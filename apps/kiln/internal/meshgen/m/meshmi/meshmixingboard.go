package meshmi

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mmxbDefaultPreset = "studio"
	mmxbDefaultScale  = 1.0
	mmxbDefaultSeed   = int64(1)
	mmxbMinChannels   = 8
	mmxbMaxChannels   = 24
)

// meshmixingboardCommand generates procedural audio mixing consoles, broadcast desks, and stage lighting boards.
var MeshmixingboardCommand = &clikit.Command{
	Name:    "meshmixingboard",
	Summary: "Generate procedural studio, live FOH, broadcast, compact, DMX lighting, and vintage mixing console GLBs",
	Define:  mmxbDefine,
}

type mmxbOptions struct {
	preset   string
	scale    float64
	channels int
	lit      bool
	stand    bool
	finish   string
	seed     int64
}

type mmxbReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	Channels    int        `json:"channels"`
	Lit         bool       `json:"lit"`
	Stand       bool       `json:"stand"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mmxbResult struct {
	clikit.Result
	mmxbReport
}

func mmxbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		channels int
		lit      bool
		stand    bool
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output `.glb` file path (required)")
	fs.StringVar(&preset, "style", mmxbDefaultPreset, "console `style`: studio, live, broadcast, compact, lighting, or vintage")
	fs.Float64Var(&scale, "scale", mmxbDefaultScale, "uniform scale `factor` (> 0)")
	fs.IntVar(&channels, "channels", 0, "number of channel `strips` (0 uses style default, else 8..24)")
	fs.BoolVar(&lit, "lit", true, "include backlit VU meter bridge, glowing LED level ladders, and touchscreens")
	fs.BoolVar(&stand, "stand", true, "include floor console pedestal legs or flight-case stand")
	fs.StringVar(&finish, "finish", "", "surface `finish`: studio, black, vintage, broadcast, or cyber (empty uses style default)")
	fs.Int64Var(&seed, "seed", mmxbDefaultSeed, "deterministic PRNG `seed` for fader, knob, and LED meter variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mixingboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mixingboard needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		if !mmxbValidPreset(presetNorm) {
			return clikit.Usagef("-style must be studio, live, broadcast, compact, lighting, or vintage, got %q", preset)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if channels != 0 && (channels < mmxbMinChannels || channels > mmxbMaxChannels) {
			return clikit.Usagef("-channels must be 0 or in [%d, %d], got %d", mmxbMinChannels, mmxbMaxChannels, channels)
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		if finishNorm != "" && !mmxbValidFinish(finishNorm) {
			return clikit.Usagef("-finish must be studio, black, vintage, broadcast, or cyber, got %q", finish)
		}

		opts := mmxbOptions{
			preset:   presetNorm,
			scale:    scale,
			channels: channels,
			lit:      lit,
			stand:    stand,
			finish:   finishNorm,
			seed:     seed,
		}

		built, rep, err := mmxbBuild(opts)
		if err != nil {
			return err
		}
		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh mixingboard: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh mixingboard: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh mixingboard: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := mmxbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmixingboard"},
			mmxbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, channels=%d, lit=%t, stand=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Channels, rep.Lit, rep.Stand, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmxbValidPreset(p string) bool {
	switch p {
	case "studio", "live", "broadcast", "compact", "lighting", "vintage":
		return true
	default:
		return false
	}
}

func mmxbValidFinish(f string) bool {
	switch f {
	case "studio", "black", "vintage", "broadcast", "cyber":
		return true
	default:
		return false
	}
}

func mmxbPresetDefaultChannels(preset string) int {
	switch preset {
	case "studio":
		return 24
	case "live":
		return 16
	case "broadcast":
		return 10
	case "compact":
		return 12
	case "lighting":
		return 16
	case "vintage":
		return 12
	default:
		return 16
	}
}

func mmxbPresetDefaultFinish(preset string) string {
	switch preset {
	case "studio":
		return "studio"
	case "live":
		return "black"
	case "broadcast":
		return "broadcast"
	case "compact":
		return "black"
	case "lighting":
		return "cyber"
	case "vintage":
		return "vintage"
	default:
		return "studio"
	}
}

type mmxbPalette struct {
	chassis      [3]float32
	chassisRough float32
	chassisMetal float32
	armrest      [3]float32
	cheeks       [3]float32
	cheeksRough  float32
	cheeksMetal  float32
	metal        [3]float32
	potRed       [3]float32
	potBlue      [3]float32
	potYellow    [3]float32
	ledGreen     [3]float32
	ledAmber     [3]float32
	ledRed       [3]float32
	screen       [3]float32
}

func mmxbFinishPalette(finish, preset string) mmxbPalette {
	woodCheeks := preset == "studio" || preset == "vintage" || preset == "broadcast"
	switch finish {
	case "black":
		pal := mmxbPalette{
			chassis:      mmxbHex(0x1b, 0x1e, 0x24),
			chassisRough: 0.46,
			chassisMetal: 0.42,
			armrest:      mmxbHex(0x12, 0x13, 0x17),
			cheeks:       mmxbHex(0x52, 0x58, 0x62),
			cheeksRough:  0.28,
			cheeksMetal:  0.84,
			metal:        mmxbHex(0xc4, 0xcc, 0xd4),
			potRed:       mmxbHex(0xd4, 0x32, 0x2c),
			potBlue:      mmxbHex(0x28, 0x76, 0xc8),
			potYellow:    mmxbHex(0xe0, 0xb2, 0x2c),
			ledGreen:     mmxbHex(0x20, 0xdc, 0x5c),
			ledAmber:     mmxbHex(0xff, 0xb8, 0x38),
			ledRed:       mmxbHex(0xff, 0x2c, 0x2c),
			screen:       mmxbHex(0x1e, 0xc8, 0xe8),
		}
		if woodCheeks {
			pal.cheeks = mmxbHex(0x2c, 0x22, 0x1c)
			pal.cheeksRough = 0.52
			pal.cheeksMetal = 0.08
		}
		return pal
	case "vintage":
		return mmxbPalette{
			chassis:      mmxbHex(0x66, 0x6b, 0x66),
			chassisRough: 0.58,
			chassisMetal: 0.34,
			armrest:      mmxbHex(0x2b, 0x1d, 0x14),
			cheeks:       mmxbHex(0x78, 0x46, 0x22),
			cheeksRough:  0.48,
			cheeksMetal:  0.05,
			metal:        mmxbHex(0xb4, 0xae, 0x9e),
			potRed:       mmxbHex(0x9e, 0x2a, 0x24),
			potBlue:      mmxbHex(0x3a, 0x5e, 0x7c),
			potYellow:    mmxbHex(0xdc, 0xc8, 0x9c),
			ledGreen:     mmxbHex(0x38, 0xc4, 0x54),
			ledAmber:     mmxbHex(0xff, 0xa8, 0x38),
			ledRed:       mmxbHex(0xe8, 0x32, 0x24),
			screen:       mmxbHex(0xff, 0xaa, 0x30),
		}
	case "broadcast":
		return mmxbPalette{
			chassis:      mmxbHex(0x32, 0x38, 0x42),
			chassisRough: 0.48,
			chassisMetal: 0.36,
			armrest:      mmxbHex(0x18, 0x1c, 0x24),
			cheeks:       mmxbHex(0x96, 0x6a, 0x42),
			cheeksRough:  0.50,
			cheeksMetal:  0.06,
			metal:        mmxbHex(0xc8, 0xd0, 0xd8),
			potRed:       mmxbHex(0xe2, 0x2e, 0x2e),
			potBlue:      mmxbHex(0x2a, 0x78, 0xd2),
			potYellow:    mmxbHex(0xeb, 0xb8, 0x30),
			ledGreen:     mmxbHex(0x22, 0xd8, 0x5a),
			ledAmber:     mmxbHex(0xff, 0xbc, 0x42),
			ledRed:       mmxbHex(0xff, 0x20, 0x20),
			screen:       mmxbHex(0x32, 0x98, 0xf4),
		}
	case "cyber":
		return mmxbPalette{
			chassis:      mmxbHex(0x16, 0x19, 0x26),
			chassisRough: 0.38,
			chassisMetal: 0.56,
			armrest:      mmxbHex(0x0f, 0x11, 0x1a),
			cheeks:       mmxbHex(0x3e, 0x46, 0x66),
			cheeksRough:  0.26,
			cheeksMetal:  0.82,
			metal:        mmxbHex(0xd0, 0xd8, 0xe8),
			potRed:       mmxbHex(0xf0, 0x2a, 0x78),
			potBlue:      mmxbHex(0x00, 0xc8, 0xff),
			potYellow:    mmxbHex(0xf2, 0xe0, 0x28),
			ledGreen:     mmxbHex(0x1c, 0xf2, 0x7c),
			ledAmber:     mmxbHex(0xff, 0xb4, 0x28),
			ledRed:       mmxbHex(0xff, 0x28, 0x68),
			screen:       mmxbHex(0x00, 0xe8, 0xff),
		}
	default: // studio
		pal := mmxbPalette{
			chassis:      mmxbHex(0x2e, 0x32, 0x38),
			chassisRough: 0.48,
			chassisMetal: 0.38,
			armrest:      mmxbHex(0x18, 0x18, 0x1c),
			cheeks:       mmxbHex(0x5a, 0x34, 0x1d),
			cheeksRough:  0.46,
			cheeksMetal:  0.06,
			metal:        mmxbHex(0xb8, 0xc0, 0xc8),
			potRed:       mmxbHex(0xd6, 0x34, 0x2c),
			potBlue:      mmxbHex(0x28, 0x74, 0xc6),
			potYellow:    mmxbHex(0xe5, 0xb8, 0x2e),
			ledGreen:     mmxbHex(0x22, 0xd6, 0x5a),
			ledAmber:     mmxbHex(0xff, 0xbe, 0x52),
			ledRed:       mmxbHex(0xff, 0x2e, 0x2e),
			screen:       mmxbHex(0x28, 0xb8, 0xff),
		}
		if !woodCheeks {
			pal.cheeks = mmxbHex(0x78, 0x80, 0x8a)
			pal.cheeksRough = 0.30
			pal.cheeksMetal = 0.80
		}
		return pal
	}
}

func mmxbHex(r, g, b uint8) [3]float32 {
	toLin := func(v uint8) float32 {
		s := float64(v) / 255.0
		if s <= 0.04045 {
			return float32(s / 12.92)
		}
		return float32(math.Pow((s+0.055)/1.055, 2.4))
	}
	return [3]float32{toLin(r), toLin(g), toLin(b)}
}

// mmxbRNG is a deterministic splitmix64 PRNG so outputs are identical across platforms.
type mmxbRNG struct {
	state uint64
}

func mmxbNewRNG(seed int64) *mmxbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mmxbRNG{state: s}
}

func (r *mmxbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmxbRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mmxbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mmxbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mmxbBuckets struct {
	chassis   *mmxbSubmesh
	armrest   *mmxbSubmesh
	cheeks    *mmxbSubmesh
	metal     *mmxbSubmesh
	potRed    *mmxbSubmesh
	potBlue   *mmxbSubmesh
	potYellow *mmxbSubmesh
	ledGreen  *mmxbSubmesh
	ledAmber  *mmxbSubmesh
	ledRed    *mmxbSubmesh
	screen    *mmxbSubmesh
}

func (b *mmxbBuckets) all() []*mmxbSubmesh {
	return []*mmxbSubmesh{
		b.chassis, b.armrest, b.cheeks, b.metal,
		b.potRed, b.potBlue, b.potYellow,
		b.ledGreen, b.ledAmber, b.ledRed, b.screen,
	}
}

func mmxbBuild(opts mmxbOptions) (*scenemodel.Built, mmxbReport, error) {
	if opts.channels == 0 {
		opts.channels = mmxbPresetDefaultChannels(opts.preset)
	}
	if opts.finish == "" {
		opts.finish = mmxbPresetDefaultFinish(opts.preset)
	}

	b := &mmxbBuckets{
		chassis:   &mmxbSubmesh{},
		armrest:   &mmxbSubmesh{},
		cheeks:    &mmxbSubmesh{},
		metal:     &mmxbSubmesh{},
		potRed:    &mmxbSubmesh{},
		potBlue:   &mmxbSubmesh{},
		potYellow: &mmxbSubmesh{},
		ledGreen:  &mmxbSubmesh{},
		ledAmber:  &mmxbSubmesh{},
		ledRed:    &mmxbSubmesh{},
		screen:    &mmxbSubmesh{},
	}
	rng := mmxbNewRNG(opts.seed)

	switch opts.preset {
	case "studio":
		mmxbBuildStudio(opts, rng, b)
	case "live":
		mmxbBuildLive(opts, rng, b)
	case "broadcast":
		mmxbBuildBroadcast(opts, rng, b)
	case "compact":
		mmxbBuildCompact(opts, rng, b)
	case "lighting":
		mmxbBuildLighting(opts, rng, b)
	case "vintage":
		mmxbBuildVintage(opts, rng, b)
	default:
		return nil, mmxbReport{}, fmt.Errorf("gen mesh mixingboard: unknown style %q", opts.preset)
	}

	// Ground strictly at y = 0 and apply uniform scale.
	mmxbGroundAndScale(b, opts.scale)

	pal := mmxbFinishPalette(opts.finish, opts.preset)
	litMat := func(name string, col [3]float32, rough, metal, emScale float32) scenemodel.Material {
		m := scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: col[0], Y: col[1], Z: col[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
		}
		if opts.lit {
			m.Emissive = math3d.Vec3{
				X: col[0] * emScale,
				Y: col[1] * emScale,
				Z: col[2] * emScale,
			}
		} else {
			// Dim unlit lenses and screens so the console reads cleanly when powered off.
			m.BaseColor = math3d.Vec4{X: col[0] * 0.18, Y: col[1] * 0.18, Z: col[2] * 0.18, W: 1.0}
			m.Roughness = 0.25
		}
		return m
	}

	type bucketSpec struct {
		sub *mmxbSubmesh
		mat scenemodel.Material
	}
	specs := []bucketSpec{
		{b.chassis, scenemodel.Material{
			Name:      "mixingboard_chassis",
			BaseColor: math3d.Vec4{X: pal.chassis[0], Y: pal.chassis[1], Z: pal.chassis[2], W: 1.0},
			Roughness: pal.chassisRough,
			Metallic:  pal.chassisMetal,
		}},
		{b.armrest, scenemodel.Material{
			Name:      "mixingboard_armrest",
			BaseColor: math3d.Vec4{X: pal.armrest[0], Y: pal.armrest[1], Z: pal.armrest[2], W: 1.0},
			Roughness: 0.72,
			Metallic:  0.04,
		}},
		{b.cheeks, scenemodel.Material{
			Name:      "mixingboard_cheeks",
			BaseColor: math3d.Vec4{X: pal.cheeks[0], Y: pal.cheeks[1], Z: pal.cheeks[2], W: 1.0},
			Roughness: pal.cheeksRough,
			Metallic:  pal.cheeksMetal,
		}},
		{b.metal, scenemodel.Material{
			Name:      "mixingboard_metal",
			BaseColor: math3d.Vec4{X: pal.metal[0], Y: pal.metal[1], Z: pal.metal[2], W: 1.0},
			Roughness: 0.24,
			Metallic:  0.88,
		}},
		{b.potRed, scenemodel.Material{
			Name:      "mixingboard_pot_red",
			BaseColor: math3d.Vec4{X: pal.potRed[0], Y: pal.potRed[1], Z: pal.potRed[2], W: 1.0},
			Roughness: 0.36,
			Metallic:  0.08,
		}},
		{b.potBlue, scenemodel.Material{
			Name:      "mixingboard_pot_blue",
			BaseColor: math3d.Vec4{X: pal.potBlue[0], Y: pal.potBlue[1], Z: pal.potBlue[2], W: 1.0},
			Roughness: 0.36,
			Metallic:  0.08,
		}},
		{b.potYellow, scenemodel.Material{
			Name:      "mixingboard_pot_yellow",
			BaseColor: math3d.Vec4{X: pal.potYellow[0], Y: pal.potYellow[1], Z: pal.potYellow[2], W: 1.0},
			Roughness: 0.38,
			Metallic:  0.08,
		}},
		{b.ledGreen, litMat("mixingboard_led_green", pal.ledGreen, 0.20, 0.04, 1.75)},
		{b.ledAmber, litMat("mixingboard_led_amber", pal.ledAmber, 0.22, 0.04, 1.65)},
		{b.ledRed, litMat("mixingboard_led_red", pal.ledRed, 0.20, 0.04, 1.85)},
		{b.screen, litMat("mixingboard_screen", pal.screen, 0.14, 0.06, 1.40)},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	hasEmissive := false
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   sp.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
		if sp.mat.Emissive.X > 0 || sp.mat.Emissive.Y > 0 || sp.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mixingboard")
	if err := root.AddChild(node); err != nil {
		return nil, mmxbReport{}, fmt.Errorf("gen mesh mixingboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mixingboard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mixingboard",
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

	rep := mmxbReport{
		Preset:      opts.preset,
		Finish:      opts.finish,
		Scale:       opts.scale,
		Channels:    opts.channels,
		Lit:         opts.lit,
		Stand:       opts.stand,
		Seed:        opts.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		HasEmissive: hasEmissive,
		BoundsMin:   mmxbCleanVec3(bMin),
		BoundsMax:   mmxbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmxbGroundAndScale(b *mmxbBuckets, scale float64) {
	minY := math.Inf(1)
	for _, s := range b.all() {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	sf := float32(scale)
	shiftY := float32(minY)
	for _, s := range b.all() {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: p.X * sf,
				Y: (p.Y - shiftY) * sf,
				Z: p.Z * sf,
			}
		}
	}
}

func mmxbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// --- Preset builders ---

// mmxbBuildStudio builds a grand large-format SSL/Neve analog recording-studio console.
func mmxbBuildStudio(opts mmxbOptions, rng *mmxbRNG, b *mmxbBuckets) {
	chCount := opts.channels
	width := 0.54 + float64(chCount)*0.068
	depth := 1.06
	baseY := 0.0
	if opts.stand {
		baseY = 0.66
		mmxbAddPedestalStand(b, width*0.86, depth*0.74, baseY)
	} else {
		// Low rubber isolation pads when placed on a studio desk.
		for _, sx := range []float64{-width * 0.44, width * 0.44} {
			for _, sz := range []float64{-depth * 0.38, depth * 0.38} {
				mmxbAddCylinder(b.armrest, sx, 0.012, sz, 0.028, 0.028, 0.024, 10, 0)
			}
		}
		baseY = 0.024
	}

	zFront := depth * 0.50
	zBack := -depth * 0.50
	yFrontTop := baseY + 0.10
	yBackTop := baseY + 0.25

	// Main sloped analog console chassis.
	mmxbAddWedgeDeck(b.chassis, -width*0.48, width*0.48, zBack, zFront-0.06, baseY, yBackTop, yFrontTop)

	// Thick walnut side cheeks flanking the console.
	cheekW := 0.045
	for _, side := range []float64{-1, 1} {
		x0 := side * (width * 0.48)
		x1 := x0 + side*cheekW
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		mmxbAddWedgeDeck(b.cheeks, x0, x1, zBack-0.02, zFront+0.03, baseY-0.015, yBackTop+0.15, yFrontTop+0.025)
	}

	// Padded leather armrest bolster across the front edge.
	mmxbAddCylinderX(b.armrest, -width*0.48, width*0.48, yFrontTop-0.012, zFront-0.018, 0.042, 12)
	mmxbAddBox(b.armrest, 0, yFrontTop-0.032, zFront-0.048, width*0.96, 0.042, 0.062)

	// Surface helper for the sloped control deck.
	deckY := func(z float64) float64 {
		t := (z - zBack) / ((zFront - 0.06) - zBack)
		return yBackTop*(1-t) + yFrontTop*t
	}
	deckPitch := math.Atan2(yBackTop-yFrontTop, (zFront-0.06)-zBack)

	// Channel strips (left 82%) and master bus section (right 18%).
	xLeft := -width * 0.455
	xSplit := xLeft + width*0.91*0.80
	xRight := width * 0.455
	stripW := (xSplit - xLeft) / float64(chCount)

	for i := 0; i < chCount; i++ {
		cx := xLeft + (float64(i)+0.5)*stripW
		// Recessed fader track in lower deck.
		zFader := zFront - 0.22
		fy := deckY(zFader)
		mmxbAddTiltedBox(b.metal, cx, fy+0.004, zFader, 0.008, 0.005, 0.16, deckPitch)
		// Motorized fader cap at deterministic position.
		pos := rng.rangeF(-0.062, 0.062)
		capZ := zFader + pos
		capY := deckY(capZ) + 0.016
		capBucket := b.potBlue
		if i >= chCount-4 {
			capBucket = b.potYellow
		}
		mmxbAddTiltedBox(capBucket, cx, capY, capZ, 0.018, 0.016, 0.028, deckPitch)
		// Mute & solo illuminated buttons beside fader.
		btnZ := zFader - 0.115
		mmxbAddTiltedBox(b.ledRed, cx-0.010, deckY(btnZ)+0.006, btnZ, 0.011, 0.008, 0.011, deckPitch)
		mmxbAddTiltedBox(b.ledAmber, cx+0.010, deckY(btnZ)+0.006, btnZ, 0.011, 0.008, 0.011, deckPitch)

		// Five rows of color-coded EQ and aux rotary pots.
		potRows := []struct {
			z   float64
			sub *mmxbSubmesh
		}{
			{zFront - 0.40, b.potYellow},
			{zFront - 0.49, b.potBlue},
			{zFront - 0.58, b.potBlue},
			{zFront - 0.67, b.potRed},
			{zFront - 0.76, b.metal},
		}
		for _, row := range potRows {
			py := deckY(row.z) + 0.013
			mmxbAddCylinder(row.sub, cx, py, row.z, 0.011, 0.009, 0.020, 8, deckPitch)
		}
	}

	// Master section on the right: stereo master faders, bus compressor knobs, monitor dial.
	mx := (xSplit + xRight) * 0.5
	mmxbAddBox(b.metal, xSplit+0.004, deckY(0)+0.003, -0.02, 0.005, 0.006, depth*0.76)
	for _, dx := range []float64{-0.032, 0.032} {
		zf := zFront - 0.22
		mmxbAddTiltedBox(b.metal, mx+dx, deckY(zf)+0.004, zf, 0.010, 0.006, 0.17, deckPitch)
		cz := zf + rng.rangeF(-0.04, 0.03)
		mmxbAddTiltedBox(b.potRed, mx+dx, deckY(cz)+0.018, cz, 0.024, 0.018, 0.034, deckPitch)
	}
	// Large master monitor volume knob and talkback cluster.
	zMon := zFront - 0.46
	mmxbAddCylinder(b.metal, mx, deckY(zMon)+0.018, zMon, 0.034, 0.030, 0.028, 14, deckPitch)
	mmxbAddTiltedBox(b.ledGreen, mx-0.04, deckY(zMon-0.12)+0.008, zMon-0.12, 0.024, 0.010, 0.018, deckPitch)
	mmxbAddTiltedBox(b.ledRed, mx+0.04, deckY(zMon-0.12)+0.008, zMon-0.12, 0.024, 0.010, 0.018, deckPitch)

	// Elevated backlit warm analog VU meter bridge along the top rear.
	bridgeH := 0.19
	bridgeD := 0.20
	bridgeZ := zBack + bridgeD*0.50 + 0.02
	bridgeY := yBackTop + bridgeH*0.50 - 0.01
	mmxbAddTiltedBox(b.chassis, 0, bridgeY, bridgeZ, width*0.95, bridgeH, bridgeD, -0.22)

	// VU meter windows and peak LED ladders across the bridge.
	vuCount := chCount / 2
	if vuCount < 6 {
		vuCount = 6
	}
	vuSpan := width * 0.88
	vuStep := vuSpan / float64(vuCount)
	vuFaceZ := bridgeZ + bridgeD*0.50 + 0.002
	for i := 0; i < vuCount; i++ {
		vx := -vuSpan*0.5 + (float64(i)+0.5)*vuStep
		// Recessed metal bezel + warm glowing VU face.
		mmxbAddTiltedBox(b.metal, vx, bridgeY+0.012, vuFaceZ-0.004, vuStep*0.84, 0.088, 0.012, -0.22)
		mmxbAddTiltedBox(b.ledAmber, vx, bridgeY+0.012, vuFaceZ+0.002, vuStep*0.74, 0.072, 0.008, -0.22)
		// Dark needle indicator bar inside VU face.
		needleTilt := rng.rangeF(-0.35, 0.35)
		mmxbAddRotatedBox(b.chassis, vx+needleTilt*0.02, bridgeY+0.010, vuFaceZ+0.007, 0.003, 0.052, 0.004, -0.22, 0, needleTilt)
		// LED level strip below each VU window.
		level := rng.rangeF(0.35, 0.95)
		mmxbAddLEDMeterRow(b, vx, bridgeY-0.052, vuFaceZ+0.010, vuStep*0.68, level, -0.22)
	}
}

// mmxbBuildLive builds a concert FOH digital mixing desk in an aluminum-edged rolling flight-case.
func mmxbBuildLive(opts mmxbOptions, rng *mmxbRNG, b *mmxbBuckets) {
	chCount := opts.channels
	width := 0.56 + float64(chCount)*0.058
	depth := 0.88
	caseY := 0.0

	if opts.stand {
		// Rolling road flight-case base with 4 caster wheels, aluminum corner extrusions, and butterfly latches.
		wheelR := 0.048
		caseH := 0.62
		caseW := width * 0.96
		caseD := depth * 0.88
		// Four swivel casters at y=0.
		for _, sx := range []float64{-caseW * 0.42, caseW * 0.42} {
			for _, sz := range []float64{-caseD * 0.38, caseD * 0.38} {
				mmxbAddCylinderX(b.armrest, sx-0.016, sx+0.016, wheelR, sz, wheelR, 12)
				mmxbAddBox(b.metal, sx, wheelR*2+0.012, sz, 0.052, 0.024, 0.052)
			}
		}
		caseBottom := wheelR*2 + 0.024
		mmxbAddBox(b.chassis, 0, caseBottom+caseH*0.5, 0, caseW, caseH, caseD)
		// Aluminum angle extrusions along vertical corners and horizontal rims.
		trim := 0.028
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mmxbAddBox(b.cheeks, sx*(caseW*0.5), caseBottom+caseH*0.5, sz*(caseD*0.5), trim, caseH+0.01, trim)
			}
		}
		mmxbAddBox(b.cheeks, 0, caseBottom+trim*0.5, caseD*0.5, caseW+trim, trim, trim)
		mmxbAddBox(b.cheeks, 0, caseBottom+caseH-trim*0.5, caseD*0.5, caseW+trim, trim, trim)
		mmxbAddBox(b.cheeks, 0, caseBottom+trim*0.5, -caseD*0.5, caseW+trim, trim, trim)
		mmxbAddBox(b.cheeks, 0, caseBottom+caseH-trim*0.5, -caseD*0.5, caseW+trim, trim, trim)
		// Chrome butterfly latches on front and recessed handles on sides.
		for _, sx := range []float64{-caseW * 0.30, caseW * 0.30} {
			mmxbAddBox(b.metal, sx, caseBottom+caseH-0.06, caseD*0.5+0.012, 0.085, 0.070, 0.016)
		}
		for _, sx := range []float64{-1, 1} {
			mmxbAddBox(b.metal, sx*(caseW*0.5+0.010), caseBottom+caseH*0.55, 0, 0.016, 0.09, 0.16)
		}
		caseY = caseBottom + caseH
	} else {
		// Low flight-case tray feet.
		for _, sx := range []float64{-width * 0.44, width * 0.44} {
			for _, sz := range []float64{-depth * 0.40, depth * 0.40} {
				mmxbAddBox(b.armrest, sx, 0.012, sz, 0.05, 0.024, 0.05)
			}
		}
		caseY = 0.024
	}

	// Flight-case tray rim cradling the digital FOH console.
	trayH := 0.09
	mmxbAddBox(b.chassis, 0, caseY+trayH*0.5, 0, width*1.02, trayH, depth*0.96)
	mmxbAddBox(b.cheeks, -width*0.51, caseY+trayH*0.5, 0, 0.024, trayH+0.01, depth*0.97)
	mmxbAddBox(b.cheeks, width*0.51, caseY+trayH*0.5, 0, 0.024, trayH+0.01, depth*0.97)

	// Stepped digital console body inside the case.
	zFront := depth * 0.44
	zBack := -depth * 0.44
	yFrontTop := caseY + trayH + 0.05
	yBackTop := caseY + trayH + 0.16
	mmxbAddWedgeDeck(b.chassis, -width*0.48, width*0.48, zBack, zFront, caseY+trayH*0.5, yBackTop, yFrontTop)
	// Padded wrist bolster at front lip.
	mmxbAddCylinderX(b.armrest, -width*0.48, width*0.48, yFrontTop-0.008, zFront+0.012, 0.028, 10)

	deckY := func(z float64) float64 {
		t := (z - zBack) / (zFront - zBack)
		return yBackTop*(1-t) + yFrontTop*t
	}
	deckPitch := math.Atan2(yBackTop-yFrontTop, zFront-zBack)

	// Digital channel faders + glowing LED vertical channel strips.
	xLeft := -width * 0.44
	xRight := width * 0.44
	stripW := (xRight - xLeft) / float64(chCount)
	for i := 0; i < chCount; i++ {
		cx := xLeft + (float64(i)+0.5)*stripW
		zF := zFront - 0.16
		mmxbAddTiltedBox(b.metal, cx, deckY(zF)+0.004, zF, 0.007, 0.005, 0.14, deckPitch)
		cz := zF + rng.rangeF(-0.055, 0.055)
		capSub := b.potBlue
		if i == chCount-1 {
			capSub = b.potRed
		} else if i >= chCount-3 {
			capSub = b.potYellow
		}
		mmxbAddTiltedBox(capSub, cx, deckY(cz)+0.015, cz, 0.017, 0.014, 0.024, deckPitch)

		// Glowing vertical LED channel level strip beside each fader.
		level := rng.rangeF(0.25, 0.98)
		mmxbAddLEDMeterVertical(b, cx+stripW*0.30, deckY(zF)+0.008, zF, 0.11, level, deckPitch)

		// Digital encoder knob + glowing select key above fader.
		zEnc := zFront - 0.34
		mmxbAddCylinder(b.metal, cx, deckY(zEnc)+0.012, zEnc, 0.011, 0.010, 0.018, 8, deckPitch)
		mmxbAddTiltedBox(b.screen, cx, deckY(zEnc-0.045)+0.006, zEnc-0.045, stripW*0.65, 0.006, 0.016, deckPitch)
	}

	// Twin tilted touchscreens on the rear bridge.
	scrW := width * 0.36
	scrH := 0.24
	scrZ := zBack + 0.13
	scrY := yBackTop + scrH*0.52
	scrTilt := -0.34
	for _, side := range []float64{-1, 1} {
		sx := side * (width * 0.22)
		mmxbAddTiltedBox(b.chassis, sx, scrY, scrZ, scrW, scrH, 0.036, scrTilt)
		mmxbAddTiltedBox(b.metal, sx, scrY, scrZ+0.016, scrW*0.96, scrH*0.92, 0.008, scrTilt)
		mmxbAddTiltedBox(b.screen, sx, scrY, scrZ+0.021, scrW*0.89, scrH*0.82, 0.006, scrTilt)
		// Hinged support brackets behind screens.
		mmxbAddBox(b.metal, sx, yBackTop+0.06, scrZ-0.04, 0.05, 0.14, 0.04)
	}
}

// mmxbBuildBroadcast builds a radio/podcast broadcast desk with boom mic, pop filter, on-air sign, and headphones.
func mmxbBuildBroadcast(opts mmxbOptions, rng *mmxbRNG, b *mmxbBuckets) {
	chCount := opts.channels
	width := 0.84 + float64(chCount)*0.054
	depth := 0.88
	deskY := 0.0

	if opts.stand {
		deskY = 0.72
		// Sleek broadcast studio desk frame with angled legs and modesty panel.
		legW := 0.05
		for _, sx := range []float64{-width * 0.44, width * 0.44} {
			mmxbAddBox(b.chassis, sx, deskY*0.5, -depth*0.30, legW, deskY, 0.07)
			mmxbAddBox(b.chassis, sx, deskY*0.5, depth*0.30, legW, deskY, 0.07)
			mmxbAddBox(b.metal, sx, 0.03, 0, legW+0.02, 0.03, depth*0.72)
		}
		mmxbAddBox(b.cheeks, 0, deskY*0.62, -depth*0.30, width*0.86, deskY*0.52, 0.025)
	} else {
		for _, sx := range []float64{-width * 0.44, width * 0.44} {
			for _, sz := range []float64{-depth * 0.38, depth * 0.38} {
				mmxbAddCylinder(b.armrest, sx, 0.010, sz, 0.024, 0.024, 0.020, 8, 0)
			}
		}
		deskY = 0.020
	}

	// Broadcast tabletop slab with wooden side cheeks.
	topH := 0.055
	mmxbAddBox(b.chassis, 0, deskY+topH*0.5, 0, width, topH, depth)
	for _, side := range []float64{-1, 1} {
		mmxbAddBox(b.cheeks, side*(width*0.5+0.015), deskY+topH*0.5, 0, 0.03, topH+0.015, depth+0.02)
	}
	surfaceY := deskY + topH

	// Recessed broadcast mixer console module centered-left on the desk.
	mixW := width * 0.62
	mixX := -width * 0.10
	zFront := depth * 0.34
	zBack := -depth * 0.30
	yFrontTop := surfaceY + 0.045
	yBackTop := surfaceY + 0.13
	mmxbAddWedgeDeck(b.chassis, mixX-mixW*0.5, mixX+mixW*0.5, zBack, zFront, surfaceY, yBackTop, yFrontTop)
	mmxbAddCylinderX(b.armrest, mixX-mixW*0.5, mixX+mixW*0.5, yFrontTop-0.006, zFront+0.015, 0.024, 10)

	deckY := func(z float64) float64 {
		t := (z - zBack) / (zFront - zBack)
		return yBackTop*(1-t) + yFrontTop*t
	}
	deckPitch := math.Atan2(yBackTop-yFrontTop, zFront-zBack)

	stripW := (mixW * 0.90) / float64(chCount)
	x0 := mixX - mixW*0.45
	for i := 0; i < chCount; i++ {
		cx := x0 + (float64(i)+0.5)*stripW
		zf := zFront - 0.15
		mmxbAddTiltedBox(b.metal, cx, deckY(zf)+0.004, zf, 0.008, 0.005, 0.14, deckPitch)
		cz := zf + rng.rangeF(-0.045, 0.045)
		capSub := b.potBlue
		if i < 2 {
			capSub = b.potRed
		}
		mmxbAddTiltedBox(capSub, cx, deckY(cz)+0.016, cz, 0.019, 0.015, 0.028, deckPitch)
		// Big broadcast ON/OFF illuminated channel buttons.
		btnSub := b.ledGreen
		if i%3 == 0 {
			btnSub = b.ledRed
		}
		mmxbAddTiltedBox(btnSub, cx, deckY(zf+0.095)+0.008, zf+0.095, 0.020, 0.010, 0.018, deckPitch)
		// Gain & headphone trim pots.
		mmxbAddCylinder(b.potYellow, cx, deckY(zf-0.14)+0.012, zf-0.14, 0.012, 0.010, 0.018, 8, deckPitch)
	}

	// Studio timer / clock & broadcast meter bridge behind mixer.
	mmxbAddTiltedBox(b.chassis, mixX, yBackTop+0.065, zBack+0.03, mixW*0.92, 0.11, 0.07, -0.20)
	mmxbAddTiltedBox(b.screen, mixX-mixW*0.20, yBackTop+0.065, zBack+0.066, mixW*0.36, 0.072, 0.008, -0.20)
	mmxbAddLEDMeterRow(b, mixX+mixW*0.22, yBackTop+0.080, zBack+0.068, mixW*0.34, rng.rangeF(0.55, 0.90), -0.20)
	mmxbAddLEDMeterRow(b, mixX+mixW*0.22, yBackTop+0.048, zBack+0.068, mixW*0.34, rng.rangeF(0.45, 0.85), -0.20)

	// Articulated scissor boom microphone arm + condenser mic + pop filter on the left rear.
	baseP := math3d.Vec3{X: float32(-width * 0.42), Y: float32(surfaceY), Z: float32(-depth * 0.34)}
	elbowP := math3d.Vec3{X: float32(-width * 0.36), Y: float32(surfaceY + 0.44), Z: float32(-depth * 0.24)}
	tipP := math3d.Vec3{X: float32(-width * 0.12), Y: float32(surfaceY + 0.36), Z: float32(depth * 0.06)}
	mmxbAddCylinder(b.metal, float64(baseP.X), float64(baseP.Y)+0.025, float64(baseP.Z), 0.032, 0.028, 0.050, 10, 0)
	mmxbAddTube(b.metal, baseP, elbowP, 0.010, 8)
	mmxbAddTube(b.metal, math3d.Vec3{X: baseP.X, Y: baseP.Y + 0.03, Z: baseP.Z + 0.02}, math3d.Vec3{X: elbowP.X, Y: elbowP.Y - 0.03, Z: elbowP.Z + 0.02}, 0.007, 8)
	mmxbAddCylinder(b.chassis, float64(elbowP.X), float64(elbowP.Y), float64(elbowP.Z), 0.018, 0.018, 0.032, 8, math.Pi/2)
	mmxbAddTube(b.metal, elbowP, tipP, 0.009, 8)
	// Broadcast condenser microphone body & grille.
	mmxbAddCylinder(b.chassis, float64(tipP.X), float64(tipP.Y)-0.05, float64(tipP.Z), 0.026, 0.026, 0.11, 10, 0.35)
	mmxbAddCylinder(b.metal, float64(tipP.X), float64(tipP.Y)-0.11, float64(tipP.Z)+0.02, 0.024, 0.020, 0.045, 10, 0.35)
	// Circular pop filter in front of microphone.
	popP := math3d.Vec3{X: tipP.X, Y: tipP.Y - 0.06, Z: tipP.Z + 0.095}
	mmxbAddTube(b.metal, tipP, popP, 0.004, 6)
	mmxbAddCylinder(b.armrest, float64(popP.X), float64(popP.Y), float64(popP.Z), 0.065, 0.065, 0.012, 14, math.Pi/2)

	// ON-AIR red light sign on rear-right riser pole.
	signX := width * 0.34
	signZ := -depth * 0.30
	poleH := 0.34
	mmxbAddCylinder(b.metal, signX, surfaceY+poleH*0.5, signZ, 0.014, 0.014, poleH, 8, 0)
	mmxbAddCylinder(b.chassis, signX, surfaceY+0.01, signZ, 0.055, 0.050, 0.02, 10, 0)
	mmxbAddBox(b.chassis, signX, surfaceY+poleH+0.055, signZ, 0.28, 0.11, 0.075)
	mmxbAddBox(b.ledRed, signX, surfaceY+poleH+0.055, signZ+0.039, 0.24, 0.078, 0.008)

	// Studio monitoring headphones resting on the right side of the desk.
	hpX := width * 0.34
	hpZ := depth * 0.12
	mmxbAddCylinder(b.armrest, hpX-0.065, surfaceY+0.042, hpZ, 0.042, 0.042, 0.032, 12, math.Pi/2)
	mmxbAddCylinder(b.chassis, hpX-0.065, surfaceY+0.042, hpZ-0.018, 0.036, 0.032, 0.016, 12, math.Pi/2)
	mmxbAddCylinder(b.armrest, hpX+0.065, surfaceY+0.042, hpZ, 0.042, 0.042, 0.032, 12, math.Pi/2)
	mmxbAddCylinder(b.chassis, hpX+0.065, surfaceY+0.042, hpZ+0.018, 0.036, 0.032, 0.016, 12, math.Pi/2)
	// Curved headphone headband arch.
	hpSegs := 6
	for s := 0; s < hpSegs; s++ {
		a0 := math.Pi * float64(s) / float64(hpSegs)
		a1 := math.Pi * float64(s+1) / float64(hpSegs)
		p0 := math3d.Vec3{X: float32(hpX - 0.072*math.Cos(a0)), Y: float32(surfaceY + 0.045), Z: float32(hpZ - 0.095*math.Sin(a0))}
		p1 := math3d.Vec3{X: float32(hpX - 0.072*math.Cos(a1)), Y: float32(surfaceY + 0.045), Z: float32(hpZ - 0.095*math.Sin(a1))}
		mmxbAddTube(b.armrest, p0, p1, 0.010, 6)
	}
}

// mmxbBuildCompact builds a tabletop band-rehearsal / home-studio analog mixer with XLR inputs.
func mmxbBuildCompact(opts mmxbOptions, rng *mmxbRNG, b *mmxbBuckets) {
	chCount := opts.channels
	width := 0.28 + float64(chCount)*0.038
	depth := 0.48
	baseY := 0.0

	if opts.stand {
		// Compact angled desktop riser frame lifting the mixer for ergonomic mixing.
		standH := 0.14
		for _, sx := range []float64{-width * 0.42, width * 0.42} {
			mmxbAddBox(b.metal, sx, 0.012, 0, 0.022, 0.024, depth*0.86)
			mmxbAddBox(b.metal, sx, standH*0.5, -depth*0.36, 0.022, standH, 0.022)
			mmxbAddTube(b.metal,
				math3d.Vec3{X: float32(sx), Y: 0.02, Z: float32(depth * 0.40)},
				math3d.Vec3{X: float32(sx), Y: float32(standH), Z: float32(-depth * 0.36)},
				0.010, 8)
		}
		mmxbAddBox(b.metal, 0, standH*0.55, -depth*0.36, width*0.84, 0.018, 0.018)
		baseY = 0.06
	} else {
		for _, sx := range []float64{-width * 0.44, width * 0.44} {
			for _, sz := range []float64{-depth * 0.40, depth * 0.40} {
				mmxbAddCylinder(b.armrest, sx, 0.008, sz, 0.016, 0.016, 0.016, 8, 0)
			}
		}
		baseY = 0.016
	}

	zFront := depth * 0.48
	zBack := -depth * 0.48
	yFrontTop := baseY + 0.055
	yBackTop := baseY + 0.135
	if opts.stand {
		yBackTop += 0.06
	}

	mmxbAddWedgeDeck(b.chassis, -width*0.48, width*0.48, zBack, zFront, baseY, yBackTop, yFrontTop)
	for _, side := range []float64{-1, 1} {
		x0 := side * (width * 0.48)
		x1 := x0 + side*0.022
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		mmxbAddWedgeDeck(b.cheeks, x0, x1, zBack-0.008, zFront+0.008, baseY-0.006, yBackTop+0.012, yFrontTop+0.010)
	}

	deckY := func(z float64) float64 {
		t := (z - zBack) / (zFront - zBack)
		return yBackTop*(1-t) + yFrontTop*t
	}
	deckPitch := math.Atan2(yBackTop-yFrontTop, zFront-zBack)

	xLeft := -width * 0.44
	xSplit := xLeft + width*0.88*0.80
	xRight := width * 0.44
	stripW := (xSplit - xLeft) / float64(chCount)

	for i := 0; i < chCount; i++ {
		cx := xLeft + (float64(i)+0.5)*stripW
		// Top-rear circular XLR microphone input socket + TRS line jack.
		zXLR := zBack + 0.055
		mmxbAddCylinder(b.metal, cx, deckY(zXLR)+0.005, zXLR, 0.012, 0.012, 0.009, 10, deckPitch)
		mmxbAddCylinder(b.armrest, cx, deckY(zXLR)+0.007, zXLR, 0.0085, 0.0085, 0.009, 8, deckPitch)
		zTRS := zBack + 0.095
		mmxbAddCylinder(b.metal, cx, deckY(zTRS)+0.005, zTRS, 0.006, 0.006, 0.008, 8, deckPitch)

		// 3-band EQ color-coded rotary pots.
		mmxbAddCylinder(b.potRed, cx, deckY(zBack+0.15)+0.010, zBack+0.15, 0.009, 0.008, 0.015, 8, deckPitch)
		mmxbAddCylinder(b.potBlue, cx, deckY(zBack+0.20)+0.010, zBack+0.20, 0.009, 0.008, 0.015, 8, deckPitch)
		mmxbAddCylinder(b.potYellow, cx, deckY(zBack+0.25)+0.010, zBack+0.25, 0.009, 0.008, 0.015, 8, deckPitch)

		// Channel fader slot and cap.
		zF := zFront - 0.085
		mmxbAddTiltedBox(b.metal, cx, deckY(zF)+0.003, zF, 0.005, 0.004, 0.095, deckPitch)
		cz := zF + rng.rangeF(-0.035, 0.035)
		mmxbAddTiltedBox(b.potBlue, cx, deckY(cz)+0.012, cz, 0.014, 0.012, 0.019, deckPitch)
	}

	// Master stereo section on right: stereo LED ladder + red main fader.
	mx := (xSplit + xRight) * 0.5
	zM := zFront - 0.085
	mmxbAddTiltedBox(b.metal, mx, deckY(zM)+0.003, zM, 0.007, 0.004, 0.095, deckPitch)
	mmxbAddTiltedBox(b.potRed, mx, deckY(zM)+0.013, zM+rng.rangeF(-0.02, 0.02), 0.020, 0.013, 0.022, deckPitch)
	mmxbAddLEDMeterVertical(b, mx-0.016, deckY(zBack+0.18)+0.006, zBack+0.18, 0.12, rng.rangeF(0.45, 0.92), deckPitch)
	mmxbAddLEDMeterVertical(b, mx+0.016, deckY(zBack+0.18)+0.006, zBack+0.18, 0.12, rng.rangeF(0.45, 0.92), deckPitch)
}

// mmxbBuildLighting builds a concert/theater DMX stage lighting console with twin screens, cue faders, and gooseneck work lamps.
func mmxbBuildLighting(opts mmxbOptions, rng *mmxbRNG, b *mmxbBuckets) {
	chCount := opts.channels
	width := 0.58 + float64(chCount)*0.048
	depth := 0.74
	baseY := 0.0

	if opts.stand {
		baseY = 0.72
		// Folding X-brace steel touring stand.
		for _, sx := range []float64{-width * 0.36, width * 0.36} {
			mmxbAddTube(b.chassis,
				math3d.Vec3{X: float32(sx), Y: 0.02, Z: float32(-depth * 0.34)},
				math3d.Vec3{X: float32(sx), Y: float32(baseY), Z: float32(depth * 0.30)},
				0.018, 8)
			mmxbAddTube(b.chassis,
				math3d.Vec3{X: float32(sx), Y: 0.02, Z: float32(depth * 0.34)},
				math3d.Vec3{X: float32(sx), Y: float32(baseY), Z: float32(-depth * 0.30)},
				0.018, 8)
			mmxbAddBox(b.armrest, sx, 0.015, -depth*0.34, 0.045, 0.030, 0.060)
			mmxbAddBox(b.armrest, sx, 0.015, depth*0.34, 0.045, 0.030, 0.060)
		}
		mmxbAddBox(b.metal, 0, baseY*0.50, 0, width*0.74, 0.028, 0.028)
		mmxbAddBox(b.chassis, 0, baseY-0.015, -depth*0.28, width*0.76, 0.026, 0.026)
		mmxbAddBox(b.chassis, 0, baseY-0.015, depth*0.28, width*0.76, 0.026, 0.026)
	} else {
		for _, sx := range []float64{-width * 0.44, width * 0.44} {
			for _, sz := range []float64{-depth * 0.36, depth * 0.36} {
				mmxbAddCylinder(b.armrest, sx, 0.010, sz, 0.024, 0.024, 0.020, 8, 0)
			}
		}
		baseY = 0.020
	}

	zFront := depth * 0.48
	zBack := -depth * 0.46
	yFrontTop := baseY + 0.07
	yBackTop := baseY + 0.16

	// Angular low-profile DMX lighting console chassis with metallic side armor.
	mmxbAddWedgeDeck(b.chassis, -width*0.48, width*0.48, zBack, zFront, baseY, yBackTop, yFrontTop)
	for _, side := range []float64{-1, 1} {
		x0 := side * (width * 0.48)
		x1 := x0 + side*0.028
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		mmxbAddWedgeDeck(b.cheeks, x0, x1, zBack-0.01, zFront+0.01, baseY, yBackTop+0.02, yFrontTop+0.015)
	}
	mmxbAddCylinderX(b.armrest, -width*0.48, width*0.48, yFrontTop-0.008, zFront+0.01, 0.024, 10)

	deckY := func(z float64) float64 {
		t := (z - zBack) / (zFront - zBack)
		return yBackTop*(1-t) + yFrontTop*t
	}
	deckPitch := math.Atan2(yBackTop-yFrontTop, zFront-zBack)

	// Left 70%: cue playback faders with backlit bump buttons.
	xLeft := -width * 0.44
	xSplit := xLeft + width*0.88*0.68
	xRight := width * 0.44
	stripW := (xSplit - xLeft) / float64(chCount)
	for i := 0; i < chCount; i++ {
		cx := xLeft + (float64(i)+0.5)*stripW
		zF := zFront - 0.15
		mmxbAddTiltedBox(b.metal, cx, deckY(zF)+0.004, zF, 0.007, 0.005, 0.13, deckPitch)
		cz := zF + rng.rangeF(-0.05, 0.05)
		capSub := b.potYellow
		if i%4 == 0 {
			capSub = b.potBlue
		}
		mmxbAddTiltedBox(capSub, cx, deckY(cz)+0.015, cz, 0.016, 0.014, 0.022, deckPitch)
		// Backlit flash/bump buttons below and above cue faders.
		btnSub := b.ledGreen
		if i%3 == 0 {
			btnSub = b.ledAmber
		}
		mmxbAddTiltedBox(btnSub, cx, deckY(zF+0.09)+0.006, zF+0.09, stripW*0.62, 0.008, 0.016, deckPitch)
		mmxbAddTiltedBox(b.screen, cx, deckY(zF-0.095)+0.006, zF-0.095, stripW*0.62, 0.008, 0.014, deckPitch)
	}

	// Right 30%: programmer keypad grid, 4 metallic attribute encoder wheels, and red grand master fader.
	progW := xRight - xSplit
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			kx := xSplit + 0.04 + float64(c)*(progW*0.16)
			kz := zFront - 0.07 - float64(r)*0.036
			mmxbAddTiltedBox(b.potBlue, kx, deckY(kz)+0.008, kz, 0.020, 0.010, 0.020, deckPitch)
		}
	}
	// Four DMX attribute encoder wheels (pan/tilt/dimmer/color).
	for e := 0; e < 4; e++ {
		ex := xSplit + 0.04 + float64(e)*(progW*0.21)
		ez := zFront - 0.27
		mmxbAddCylinderX(b.metal, ex-0.012, ex+0.012, deckY(ez)+0.012, ez, 0.024, 12)
	}
	// Grand master red fader on far right.
	gmX := xRight - 0.035
	mmxbAddTiltedBox(b.metal, gmX, deckY(zFront-0.14)+0.004, zFront-0.14, 0.009, 0.005, 0.13, deckPitch)
	mmxbAddTiltedBox(b.potRed, gmX, deckY(zFront-0.16)+0.016, zFront-0.16, 0.022, 0.015, 0.026, deckPitch)

	// Hinged twin wide touchscreens along the rear.
	scrW := width * 0.42
	scrH := 0.25
	scrZ := zBack + 0.10
	scrY := yBackTop + scrH*0.50
	scrTilt := -0.32
	for _, side := range []float64{-1, 1} {
		sx := side * (width * 0.23)
		mmxbAddTiltedBox(b.chassis, sx, scrY, scrZ, scrW, scrH, 0.032, scrTilt)
		mmxbAddTiltedBox(b.screen, sx, scrY, scrZ+0.017, scrW*0.91, scrH*0.84, 0.006, scrTilt)
	}

	// Twin gooseneck work lamps rising from rear corners and curving forward over the faders.
	for _, side := range []float64{-1, 1} {
		lx := side * (width * 0.45)
		p0 := math3d.Vec3{X: float32(lx), Y: float32(yBackTop), Z: float32(zBack + 0.04)}
		p1 := math3d.Vec3{X: float32(lx), Y: float32(yBackTop + 0.22), Z: float32(zBack + 0.02)}
		p2 := math3d.Vec3{X: float32(lx * 0.92), Y: float32(yBackTop + 0.34), Z: float32(zBack + 0.14)}
		p3 := math3d.Vec3{X: float32(lx * 0.86), Y: float32(yBackTop + 0.30), Z: float32(zBack + 0.26)}
		mmxbAddCylinder(b.metal, float64(p0.X), float64(p0.Y)+0.015, float64(p0.Z), 0.016, 0.014, 0.03, 8, 0)
		mmxbAddTube(b.metal, p0, p1, 0.0065, 8)
		mmxbAddTube(b.metal, p1, p2, 0.0060, 8)
		mmxbAddTube(b.metal, p2, p3, 0.0055, 8)
		// Lamp hood and glowing warm emitter pointing down at the desk.
		mmxbAddTiltedBox(b.chassis, float64(p3.X), float64(p3.Y), float64(p3.Z)+0.015, 0.036, 0.024, 0.070, 0.45)
		mmxbAddTiltedBox(b.ledAmber, float64(p3.X), float64(p3.Y)-0.012, float64(p3.Z)+0.018, 0.028, 0.008, 0.056, 0.45)
	}
}

// mmxbBuildVintage builds a 1960s Abbey-Road style teak-and-gray tube mixing desk with giant bakelite knobs and glowing VU needles.
func mmxbBuildVintage(opts mmxbOptions, rng *mmxbRNG, b *mmxbBuckets) {
	chCount := opts.channels
	width := 0.56 + float64(chCount)*0.088
	depth := 0.92
	baseY := 0.0

	if opts.stand {
		baseY = 0.66
		// Tapered mid-century wood-and-steel splayed legs with metal ferrules.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				topP := math3d.Vec3{X: float32(sx * width * 0.42), Y: float32(baseY + 0.02), Z: float32(sz * depth * 0.34)}
				botP := math3d.Vec3{X: float32(sx * width * 0.46), Y: 0.04, Z: float32(sz * depth * 0.40)}
				mmxbAddTube(b.cheeks, botP, topP, 0.024, 10)
				mmxbAddTube(b.metal, math3d.Vec3{X: botP.X, Y: 0.0, Z: botP.Z}, botP, 0.020, 10)
			}
		}
		// Horizontal wood apron under chassis.
		mmxbAddBox(b.cheeks, 0, baseY-0.025, 0, width*0.86, 0.05, depth*0.72)
	} else {
		for _, sx := range []float64{-width * 0.44, width * 0.44} {
			for _, sz := range []float64{-depth * 0.38, depth * 0.38} {
				mmxbAddCylinder(b.armrest, sx, 0.012, sz, 0.026, 0.026, 0.024, 10, 0)
			}
		}
		baseY = 0.024
	}

	zFront := depth * 0.48
	zBack := -depth * 0.48
	yFrontTop := baseY + 0.11
	yBackTop := baseY + 0.28

	// Classic battleship-gray tube chassis with thick oiled teak side cheeks and front trim rail.
	mmxbAddWedgeDeck(b.chassis, -width*0.47, width*0.47, zBack, zFront-0.05, baseY, yBackTop, yFrontTop)
	cheekW := 0.055
	for _, side := range []float64{-1, 1} {
		x0 := side * (width * 0.47)
		x1 := x0 + side*cheekW
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		mmxbAddWedgeDeck(b.cheeks, x0, x1, zBack-0.02, zFront+0.02, baseY-0.02, yBackTop+0.17, yFrontTop+0.03)
	}
	// Front teak lip and leather bolster.
	mmxbAddBox(b.cheeks, 0, yFrontTop-0.04, zFront-0.02, width*0.95, 0.06, 0.05)
	mmxbAddCylinderX(b.armrest, -width*0.47, width*0.47, yFrontTop-0.005, zFront-0.025, 0.032, 12)

	deckY := func(z float64) float64 {
		t := (z - zBack) / ((zFront - 0.05) - zBack)
		return yBackTop*(1-t) + yFrontTop*t
	}
	deckPitch := math.Atan2(yBackTop-yFrontTop, (zFront-0.05)-zBack)

	// Channel strips with giant round bakelite rotary fader knobs and vintage toggle switches.
	xLeft := -width * 0.44
	xRight := width * 0.44
	stripW := (xRight - xLeft) / float64(chCount)
	for i := 0; i < chCount; i++ {
		cx := xLeft + (float64(i)+0.5)*stripW
		// Giant round bakelite rotary attenuator knob on lower deck.
		zMain := zFront - 0.19
		knobSub := b.potYellow
		if i >= chCount-2 {
			knobSub = b.potRed
		}
		mmxbAddCylinder(b.metal, cx, deckY(zMain)+0.006, zMain, 0.034, 0.034, 0.008, 14, deckPitch)
		mmxbAddCylinder(knobSub, cx, deckY(zMain)+0.022, zMain, 0.028, 0.024, 0.028, 14, deckPitch)
		mmxbAddCylinder(b.metal, cx, deckY(zMain)+0.037, zMain, 0.012, 0.010, 0.008, 10, deckPitch)

		// Mid-size stepped bakelite EQ & presence rotary dials.
		zEq1 := zFront - 0.36
		zEq2 := zFront - 0.50
		zEq3 := zFront - 0.64
		mmxbAddCylinder(b.potBlue, cx, deckY(zEq1)+0.016, zEq1, 0.020, 0.017, 0.022, 12, deckPitch)
		mmxbAddCylinder(b.potYellow, cx, deckY(zEq2)+0.016, zEq2, 0.020, 0.017, 0.022, 12, deckPitch)
		mmxbAddCylinder(b.potRed, cx, deckY(zEq3)+0.014, zEq3, 0.016, 0.014, 0.020, 12, deckPitch)

		// Chrome toggle switch + jewel pilot lamp.
		zSw := zFront - 0.28
		mmxbAddCylinder(b.metal, cx-0.015, deckY(zSw)+0.012, zSw, 0.003, 0.004, 0.022, 6, deckPitch+rng.rangeF(-0.35, 0.35))
		lampSub := b.ledGreen
		if i%4 == 0 {
			lampSub = b.ledRed
		}
		mmxbAddCylinder(lampSub, cx+0.016, deckY(zSw)+0.007, zSw, 0.007, 0.005, 0.010, 8, deckPitch)
	}

	// Tube-era analog VU meter bridge with oversized glowing circular VU meters and needles.
	bridgeH := 0.20
	bridgeD := 0.22
	bridgeZ := zBack + bridgeD*0.50 + 0.01
	bridgeY := yBackTop + bridgeH*0.48
	mmxbAddTiltedBox(b.chassis, 0, bridgeY, bridgeZ, width*0.94, bridgeH, bridgeD, -0.18)
	// Teak top cap on meter bridge.
	mmxbAddTiltedBox(b.cheeks, 0, bridgeY+bridgeH*0.52, bridgeZ-0.01, width*0.96, 0.026, bridgeD+0.02, -0.18)

	vuCount := chCount / 2
	if vuCount < 4 {
		vuCount = 4
	}
	if vuCount > 8 {
		vuCount = 8
	}
	vuSpan := width * 0.84
	vuStep := vuSpan / float64(vuCount)
	vuFaceZ := bridgeZ + bridgeD*0.50 + 0.004
	for i := 0; i < vuCount; i++ {
		vx := -vuSpan*0.5 + (float64(i)+0.5)*vuStep
		r := math.Min(0.058, vuStep*0.38)
		mmxbAddCylinder(b.metal, vx, bridgeY, vuFaceZ, r+0.008, r+0.008, 0.016, 16, math.Pi/2-0.18)
		mmxbAddCylinder(b.ledAmber, vx, bridgeY, vuFaceZ+0.006, r, r, 0.008, 16, math.Pi/2-0.18)
		needleTilt := rng.rangeF(-0.42, 0.42)
		mmxbAddRotatedBox(b.chassis, vx+needleTilt*0.018, bridgeY-0.004, vuFaceZ+0.012, 0.003, r*1.25, 0.004, -0.18, 0, needleTilt)
	}
}

// --- Shared console sub-assemblies ---

func mmxbAddPedestalStand(b *mmxbBuckets, spanW, spanD, height float64) {
	legX := spanW * 0.44
	for _, side := range []float64{-1, 1} {
		x := side * legX
		// Heavy floor skid foot.
		mmxbAddBox(b.chassis, x, 0.028, 0, 0.09, 0.056, spanD)
		mmxbAddBox(b.armrest, x, 0.008, -spanD*0.44, 0.10, 0.016, 0.08)
		mmxbAddBox(b.armrest, x, 0.008, spanD*0.44, 0.10, 0.016, 0.08)
		// Twin angled A-frame pedestal columns.
		mmxbAddTube(b.chassis,
			math3d.Vec3{X: float32(x), Y: 0.04, Z: float32(-spanD * 0.36)},
			math3d.Vec3{X: float32(x), Y: float32(height), Z: float32(-spanD * 0.18)},
			0.036, 10)
		mmxbAddTube(b.chassis,
			math3d.Vec3{X: float32(x), Y: 0.04, Z: float32(spanD * 0.28)},
			math3d.Vec3{X: float32(x), Y: float32(height), Z: float32(spanD * 0.12)},
			0.032, 10)
		// Upper saddle plate.
		mmxbAddBox(b.metal, x, height-0.015, 0, 0.09, 0.030, spanD*0.82)
	}
	// Structural steel crossbar and cable tray between legs.
	mmxbAddBox(b.metal, 0, height*0.36, -spanD*0.24, legX*2, 0.055, 0.055)
	mmxbAddBox(b.chassis, 0, height*0.74, -spanD*0.22, legX*2, 0.080, 0.090)
}

func mmxbAddLEDMeterRow(b *mmxbBuckets, cx, cy, cz, spanW, level, pitchRad float64) {
	segs := 6
	segW := spanW / float64(segs)
	for s := 0; s < segs; s++ {
		frac := float64(s+1) / float64(segs)
		if frac > level+0.12 {
			continue
		}
		sx := cx - spanW*0.5 + (float64(s)+0.5)*segW
		sub := b.ledGreen
		if s == segs-1 {
			sub = b.ledRed
		} else if s >= segs-2 {
			sub = b.ledAmber
		}
		mmxbAddTiltedBox(sub, sx, cy, cz, segW*0.76, 0.010, 0.006, pitchRad)
	}
}

func mmxbAddLEDMeterVertical(b *mmxbBuckets, cx, cy, cz, spanZ, level, pitchRad float64) {
	segs := 7
	segZ := spanZ / float64(segs)
	sinP := math.Sin(pitchRad)
	cosP := math.Cos(pitchRad)
	for s := 0; s < segs; s++ {
		frac := float64(s+1) / float64(segs)
		if frac > level+0.10 {
			continue
		}
		// Walk from front (+Z, low) toward back (-Z, high) along the sloped deck.
		dzLocal := spanZ*0.5 - (float64(s)+0.5)*segZ
		py := cy - dzLocal*sinP
		pz := cz + dzLocal*cosP
		sub := b.ledGreen
		if s == segs-1 {
			sub = b.ledRed
		} else if s >= segs-2 {
			sub = b.ledAmber
		}
		mmxbAddTiltedBox(sub, cx, py, pz, 0.008, 0.006, segZ*0.72, pitchRad)
	}
}

// --- Low-level deterministic mesh primitives ---

func mmxbAddQuad(s *mmxbSubmesh, p0, p1, p2, p3 math3d.Vec3, uvScale float32) {
	u := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	v := math3d.Vec3{X: p3.X - p0.X, Y: p3.Y - p0.Y, Z: p3.Z - p0.Z}
	n := mmxbNorm(mmxbCross(u, v))
	base := uint32(len(s.positions))
	w := mmxbLen(u) * uvScale
	h := mmxbLen(v) * uvScale
	s.positions = append(s.positions, p0, p1, p2, p3)
	s.normals = append(s.normals, n, n, n, n)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: w, Y: 0},
		math3d.Vec2{X: w, Y: h},
		math3d.Vec2{X: 0, Y: h},
	)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func mmxbAddBox(s *mmxbSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mmxbAddTiltedBox(s, cx, cy, cz, sx, sy, sz, 0)
}

func mmxbAddTiltedBox(s *mmxbSubmesh, cx, cy, cz, sx, sy, sz, pitchRad float64) {
	mmxbAddRotatedBox(s, cx, cy, cz, sx, sy, sz, pitchRad, 0, 0)
}

func mmxbAddRotatedBox(s *mmxbSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8]math3d.Vec3{
		mmxbXform(cx, cy, cz, -hx, -hy, -hz, rx, ry, rz),
		mmxbXform(cx, cy, cz, hx, -hy, -hz, rx, ry, rz),
		mmxbXform(cx, cy, cz, hx, hy, -hz, rx, ry, rz),
		mmxbXform(cx, cy, cz, -hx, hy, -hz, rx, ry, rz),
		mmxbXform(cx, cy, cz, -hx, -hy, hz, rx, ry, rz),
		mmxbXform(cx, cy, cz, hx, -hy, hz, rx, ry, rz),
		mmxbXform(cx, cy, cz, hx, hy, hz, rx, ry, rz),
		mmxbXform(cx, cy, cz, -hx, hy, hz, rx, ry, rz),
	}
	// Front (+Z), Back (-Z), Right (+X), Left (-X), Top (+Y), Bottom (-Y).
	mmxbAddQuad(s, corners[4], corners[5], corners[6], corners[7], 1)
	mmxbAddQuad(s, corners[1], corners[0], corners[3], corners[2], 1)
	mmxbAddQuad(s, corners[5], corners[1], corners[2], corners[6], 1)
	mmxbAddQuad(s, corners[0], corners[4], corners[7], corners[3], 1)
	mmxbAddQuad(s, corners[7], corners[6], corners[2], corners[3], 1)
	mmxbAddQuad(s, corners[0], corners[1], corners[5], corners[4], 1)
}

// mmxbAddWedgeDeck builds a trapezoidal console chassis sloped from yBackTop at zBack down to yFrontTop at zFront.
func mmxbAddWedgeDeck(s *mmxbSubmesh, x0, x1, zBack, zFront, yBot, yBackTop, yFrontTop float64) {
	c0 := math3d.Vec3{X: float32(x0), Y: float32(yBot), Z: float32(zBack)}
	c1 := math3d.Vec3{X: float32(x1), Y: float32(yBot), Z: float32(zBack)}
	c2 := math3d.Vec3{X: float32(x1), Y: float32(yBackTop), Z: float32(zBack)}
	c3 := math3d.Vec3{X: float32(x0), Y: float32(yBackTop), Z: float32(zBack)}
	c4 := math3d.Vec3{X: float32(x0), Y: float32(yBot), Z: float32(zFront)}
	c5 := math3d.Vec3{X: float32(x1), Y: float32(yBot), Z: float32(zFront)}
	c6 := math3d.Vec3{X: float32(x1), Y: float32(yFrontTop), Z: float32(zFront)}
	c7 := math3d.Vec3{X: float32(x0), Y: float32(yFrontTop), Z: float32(zFront)}

	mmxbAddQuad(s, c4, c5, c6, c7, 1) // Front
	mmxbAddQuad(s, c1, c0, c3, c2, 1) // Back
	mmxbAddQuad(s, c5, c1, c2, c6, 1) // Right
	mmxbAddQuad(s, c0, c4, c7, c3, 1) // Left
	mmxbAddQuad(s, c7, c6, c2, c3, 1) // Top sloped deck
	mmxbAddQuad(s, c0, c1, c5, c4, 1) // Bottom
}

func mmxbAddCylinder(s *mmxbSubmesh, cx, cy, cz, rBot, rTop, h float64, segs int, pitchRad float64) {
	if segs < 6 {
		segs = 6
	}
	hh := h * 0.5
	botRing := make([]math3d.Vec3, segs)
	topRing := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		botRing[i] = mmxbXform(cx, cy, cz, rBot*ca, -hh, rBot*sa, pitchRad, 0, 0)
		topRing[i] = mmxbXform(cx, cy, cz, rTop*ca, hh, rTop*sa, pitchRad, 0, 0)
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		mmxbAddQuad(s, botRing[j], botRing[i], topRing[i], topRing[j], 1)
	}
	topCenter := mmxbXform(cx, cy, cz, 0, hh, 0, pitchRad, 0, 0)
	botCenter := mmxbXform(cx, cy, cz, 0, -hh, 0, pitchRad, 0, 0)
	topN := mmxbNorm(mmxbSub(topCenter, botCenter))
	botN := math3d.Vec3{X: -topN.X, Y: -topN.Y, Z: -topN.Z}

	// Top cap.
	tcIdx := uint32(len(s.positions))
	s.positions = append(s.positions, topCenter)
	s.normals = append(s.normals, topN)
	s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		s.positions = append(s.positions, topRing[i])
		s.normals = append(s.normals, topN)
		s.uvs = append(s.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		s.indices = append(s.indices, tcIdx, tcIdx+1+uint32(j), tcIdx+1+uint32(i))
	}

	// Bottom cap.
	bcIdx := uint32(len(s.positions))
	s.positions = append(s.positions, botCenter)
	s.normals = append(s.normals, botN)
	s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		s.positions = append(s.positions, botRing[i])
		s.normals = append(s.normals, botN)
		s.uvs = append(s.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		s.indices = append(s.indices, bcIdx, bcIdx+1+uint32(i), bcIdx+1+uint32(j))
	}
}

func mmxbAddCylinderX(s *mmxbSubmesh, x0, x1, cy, cz, r float64, segs int) {
	mmxbAddTube(s,
		math3d.Vec3{X: float32(x0), Y: float32(cy), Z: float32(cz)},
		math3d.Vec3{X: float32(x1), Y: float32(cy), Z: float32(cz)},
		r, segs)
}

func mmxbAddTube(s *mmxbSubmesh, p0, p1 math3d.Vec3, r float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	axis := mmxbSub(p1, p0)
	length := mmxbLen(axis)
	if length < 1e-6 {
		return
	}
	dir := math3d.Vec3{X: axis.X / length, Y: axis.Y / length, Z: axis.Z / length}
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.95 {
		up = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	t1 := mmxbNorm(mmxbCross(dir, up))
	t2 := mmxbNorm(mmxbCross(dir, t1))

	rf := float32(r)
	ring0 := make([]math3d.Vec3, segs)
	ring1 := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		off := math3d.Vec3{
			X: (t1.X*ca + t2.X*sa) * rf,
			Y: (t1.Y*ca + t2.Y*sa) * rf,
			Z: (t1.Z*ca + t2.Z*sa) * rf,
		}
		ring0[i] = math3d.Vec3{X: p0.X + off.X, Y: p0.Y + off.Y, Z: p0.Z + off.Z}
		ring1[i] = math3d.Vec3{X: p1.X + off.X, Y: p1.Y + off.Y, Z: p1.Z + off.Z}
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		mmxbAddQuad(s, ring0[i], ring0[j], ring1[j], ring1[i], 1)
	}

	// End caps.
	cap0N := math3d.Vec3{X: -dir.X, Y: -dir.Y, Z: -dir.Z}
	c0Idx := uint32(len(s.positions))
	s.positions = append(s.positions, p0)
	s.normals = append(s.normals, cap0N)
	s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < segs; i++ {
		s.positions = append(s.positions, ring0[i])
		s.normals = append(s.normals, cap0N)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		s.indices = append(s.indices, c0Idx, c0Idx+1+uint32(j), c0Idx+1+uint32(i))
	}

	c1Idx := uint32(len(s.positions))
	s.positions = append(s.positions, p1)
	s.normals = append(s.normals, dir)
	s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < segs; i++ {
		s.positions = append(s.positions, ring1[i])
		s.normals = append(s.normals, dir)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		s.indices = append(s.indices, c1Idx, c1Idx+1+uint32(i), c1Idx+1+uint32(j))
	}
}

func mmxbXform(cx, cy, cz, lx, ly, lz, rx, ry, rz float64) math3d.Vec3 {
	// Rotate X, then Y, then Z, then translate.
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		ly, lz = ly*c-lz*s, ly*s+lz*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		lx, lz = lx*c+lz*s, -lx*s+lz*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		lx, ly = lx*c-ly*s, lx*s+ly*c
	}
	return math3d.Vec3{
		X: float32(cx + lx),
		Y: float32(cy + ly),
		Z: float32(cz + lz),
	}
}

func mmxbSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mmxbCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mmxbLen(v math3d.Vec3) float32 {
	return float32(math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z)))
}

func mmxbNorm(v math3d.Vec3) math3d.Vec3 {
	l := mmxbLen(v)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: v.X / l, Y: v.Y / l, Z: v.Z / l}
}
