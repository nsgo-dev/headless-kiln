package meshde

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
	mdstrDefaultStyle  = "stealth"
	mdstrDefaultWidth  = 14.0
	mdstrDefaultDepth  = 84.0
	mdstrDefaultHeight = 20.0
	mdstrDefaultTurret = 0.0
	mdstrDefaultLit    = true
	mdstrDefaultSeed   = int64(1)

	mdstrMinWidth  = 4.0
	mdstrMaxWidth  = 40.0
	mdstrMinDepth  = 20.0
	mdstrMaxDepth  = 240.0
	mdstrMinHeight = 6.0
	mdstrMaxHeight = 60.0
	mdstrMinTurret = -60.0
	mdstrMaxTurret = 60.0
)

var MeshdestroyerCommand = &clikit.Command{
	Name:    "meshdestroyer",
	Summary: "Generate procedural stealth guided-missile destroyer, WWII twin-funnel fleet destroyer, and sci-fi railgun corvette GLBs",
	Define:  mdstrDefine,
}

type mdstrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Turret float64
	Lit    bool
	Seed   int64
}

type mdstrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Turret    float64    `json:"turret"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	Bytes     int        `json:"bytes,omitempty"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdstrResult struct {
	clikit.Result
	mdstrReport
}

func mdstrStyles() []string {
	return []string{"stealth", "ww2", "corvette"}
}

func mdstrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		turret  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdstrDefaultStyle,
		fmt.Sprintf("destroyer `style`: %s", strings.Join(mdstrStyles(), ", ")))
	fs.Float64Var(&width, "width", mdstrDefaultWidth, "overall hull beam `width` in meters (4..40)")
	fs.Float64Var(&depth, "depth", mdstrDefaultDepth, "overall hull length `depth` along Z in meters (20..240)")
	fs.Float64Var(&height, "height", mdstrDefaultHeight, "overall warship `height` from keel to mast top in meters (6..60)")
	fs.Float64Var(&turret, "turret", mdstrDefaultTurret, "main bow turret yaw `angle` in degrees (-60..60)")
	fs.BoolVar(&lit, "lit", mdstrDefaultLit, "enable glowing bridge windows, mast navigation lights, and deck floodlights")
	fs.Int64Var(&seed, "seed", mdstrDefaultSeed, "deterministic PRNG `seed` for radar orientation and deck detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh destroyer takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh destroyer needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "stealth", "ww2", "corvette":
		default:
			return clikit.Usagef("-style must be stealth, ww2, or corvette, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mdstrMinWidth || width > mdstrMaxWidth {
			return clikit.Usagef("-width must be in [%.0f, %.0f], got %v", mdstrMinWidth, mdstrMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mdstrMinDepth || depth > mdstrMaxDepth {
			return clikit.Usagef("-depth must be in [%.0f, %.0f], got %v", mdstrMinDepth, mdstrMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mdstrMinHeight || height > mdstrMaxHeight {
			return clikit.Usagef("-height must be in [%.0f, %.0f], got %v", mdstrMinHeight, mdstrMaxHeight, height)
		}
		if math.IsNaN(turret) || math.IsInf(turret, 0) || turret < mdstrMinTurret || turret > mdstrMaxTurret {
			return clikit.Usagef("-turret must be in [%.0f, %.0f], got %v", mdstrMinTurret, mdstrMaxTurret, turret)
		}

		opts := mdstrOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Turret: turret,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mdstrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdstrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshdestroyer"},
			mdstrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, turret=%.1f, lit=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Turret, rep.Lit, rep.Vertices, rep.Triangles, rep.Materials)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Deterministic PRNG ---

type mdstrRNG struct {
	state uint64
}

func mdstrNewRNG(seed int64) *mdstrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mdstrRNG{state: s}
}

func (r *mdstrRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mdstrRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mdstrRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// --- Material palette and submesh accumulator ---

type mdstrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mdstrMaterialSlot struct {
	name      string
	color     [3]float64
	emissive  [3]float64
	roughness float32
	metallic  float32
	sub       *mdstrSubmesh
}

type mdstrMats struct {
	antifouling *mdstrSubmesh
	hullSteel   *mdstrSubmesh
	deckNonskid *mdstrSubmesh
	darkIron    *mdstrSubmesh
	deckMarking *mdstrSubmesh
	safety      *mdstrSubmesh
	bridgeGlass *mdstrSubmesh
	bridgeGlow  *mdstrSubmesh
	navRed      *mdstrSubmesh
	navGreen    *mdstrSubmesh
	floodlight  *mdstrSubmesh
	slots       []mdstrMaterialSlot
}

func mdstrNewMats(style string) *mdstrMats {
	antiCol := [3]float64{0.44, 0.12, 0.10}
	antiRough := float32(0.68)
	antiMetal := float32(0.08)

	hullCol := [3]float64{0.38, 0.41, 0.45}
	hullRough := float32(0.52)
	hullMetal := float32(0.45)

	deckCol := [3]float64{0.20, 0.22, 0.24}
	safetyCol := [3]float64{0.84, 0.42, 0.10}

	bridgeGlowCol := [3]float64{0.98, 0.90, 0.72}
	bridgeGlowEm := [3]float64{2.10, 1.75, 1.15}
	floodEm := [3]float64{2.40, 2.30, 2.00}

	switch style {
	case "ww2":
		hullCol = [3]float64{0.42, 0.44, 0.46}
		hullRough = 0.60
		hullMetal = 0.40
		deckCol = [3]float64{0.26, 0.25, 0.23}
		safetyCol = [3]float64{0.76, 0.34, 0.12}
	case "corvette":
		antiCol = [3]float64{0.12, 0.16, 0.20}
		antiRough = 0.54
		antiMetal = 0.28
		hullCol = [3]float64{0.22, 0.25, 0.30}
		hullRough = 0.42
		hullMetal = 0.62
		deckCol = [3]float64{0.14, 0.16, 0.19}
		safetyCol = [3]float64{0.82, 0.58, 0.12}
		bridgeGlowCol = [3]float64{0.18, 0.88, 0.98}
		bridgeGlowEm = [3]float64{0.35, 2.30, 2.75}
		floodEm = [3]float64{2.05, 2.35, 2.55}
	}

	m := &mdstrMats{
		antifouling: &mdstrSubmesh{},
		hullSteel:   &mdstrSubmesh{},
		deckNonskid: &mdstrSubmesh{},
		darkIron:    &mdstrSubmesh{},
		deckMarking: &mdstrSubmesh{},
		safety:      &mdstrSubmesh{},
		bridgeGlass: &mdstrSubmesh{},
		bridgeGlow:  &mdstrSubmesh{},
		navRed:      &mdstrSubmesh{},
		navGreen:    &mdstrSubmesh{},
		floodlight:  &mdstrSubmesh{},
	}

	m.slots = []mdstrMaterialSlot{
		{
			name:      "antifouling_hull",
			color:     antiCol,
			roughness: antiRough,
			metallic:  antiMetal,
			sub:       m.antifouling,
		},
		{
			name:      "naval_hull_steel",
			color:     hullCol,
			roughness: hullRough,
			metallic:  hullMetal,
			sub:       m.hullSteel,
		},
		{
			name:      "nonskid_weather_deck",
			color:     deckCol,
			roughness: 0.86,
			metallic:  0.10,
			sub:       m.deckNonskid,
		},
		{
			name:      "gunmetal_hardware",
			color:     [3]float64{0.14, 0.15, 0.17},
			roughness: 0.44,
			metallic:  0.82,
			sub:       m.darkIron,
		},
		{
			name:      "deck_marking_white",
			color:     [3]float64{0.86, 0.87, 0.85},
			roughness: 0.55,
			metallic:  0.08,
			sub:       m.deckMarking,
		},
		{
			name:      "safety_orange",
			color:     safetyCol,
			roughness: 0.46,
			metallic:  0.15,
			sub:       m.safety,
		},
		{
			name:      "armored_bridge_glass",
			color:     [3]float64{0.08, 0.12, 0.16},
			roughness: 0.14,
			metallic:  0.25,
			sub:       m.bridgeGlass,
		},
		{
			name:      "emissive_bridge_window",
			color:     bridgeGlowCol,
			emissive:  bridgeGlowEm,
			roughness: 0.16,
			metallic:  0.06,
			sub:       m.bridgeGlow,
		},
		{
			name:      "emissive_nav_port_red",
			color:     [3]float64{0.98, 0.16, 0.14},
			emissive:  [3]float64{2.60, 0.28, 0.22},
			roughness: 0.15,
			metallic:  0.05,
			sub:       m.navRed,
		},
		{
			name:      "emissive_nav_stbd_green",
			color:     [3]float64{0.14, 0.95, 0.32},
			emissive:  [3]float64{0.25, 2.40, 0.55},
			roughness: 0.15,
			metallic:  0.05,
			sub:       m.navGreen,
		},
		{
			name:      "emissive_deck_floodlight",
			color:     [3]float64{0.98, 0.97, 0.92},
			emissive:  floodEm,
			roughness: 0.18,
			metallic:  0.05,
			sub:       m.floodlight,
		},
	}
	return m
}

// --- Build and GLB export pipeline ---

func mdstrBuild(opts mdstrOptions) (*scenemodel.Built, mdstrReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mdstrDefaultStyle
	}
	switch style {
	case "stealth", "ww2", "corvette":
	default:
		return nil, mdstrReport{}, fmt.Errorf("gen mesh destroyer: unsupported style %q", style)
	}

	width := opts.Width
	if width == 0 {
		width = mdstrDefaultWidth
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mdstrMinWidth || width > mdstrMaxWidth {
		return nil, mdstrReport{}, fmt.Errorf("gen mesh destroyer: invalid width %v", width)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = mdstrDefaultDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mdstrMinDepth || depth > mdstrMaxDepth {
		return nil, mdstrReport{}, fmt.Errorf("gen mesh destroyer: invalid depth %v", depth)
	}

	height := opts.Height
	if height == 0 {
		height = mdstrDefaultHeight
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mdstrMinHeight || height > mdstrMaxHeight {
		return nil, mdstrReport{}, fmt.Errorf("gen mesh destroyer: invalid height %v", height)
	}

	turret := opts.Turret
	if math.IsNaN(turret) || math.IsInf(turret, 0) || turret < mdstrMinTurret || turret > mdstrMaxTurret {
		return nil, mdstrReport{}, fmt.Errorf("gen mesh destroyer: invalid turret angle %v", turret)
	}

	rng := mdstrNewRNG(opts.Seed)
	mats := mdstrNewMats(style)

	turretRad := turret * math.Pi / 180.0
	hullH := mdstrBuildHull(mats, style, width, depth, height)

	switch style {
	case "stealth":
		mdstrBuildStealth(mats, rng, width, depth, height, hullH, turretRad, opts.Lit)
	case "ww2":
		mdstrBuildWW2(mats, rng, width, depth, height, hullH, turretRad, opts.Lit)
	case "corvette":
		mdstrBuildCorvette(mats, rng, width, depth, height, hullH, turretRad, opts.Lit)
	}

	// Ground cleanly on y=0.
	minY := math.Inf(1)
	for _, sl := range mats.slots {
		for _, v := range sl.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sl := range mats.slots {
			for i, v := range sl.sub.positions {
				sl.sub.positions[i].Y = v.Y + shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(mats.slots))
	for _, sl := range mats.slots {
		if len(sl.sub.indices) == 0 || len(sl.sub.positions) == 0 {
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
			Material: scenemodel.Material{
				Name: sl.name,
				BaseColor: math3d.Vec4{
					X: float32(sl.color[0]),
					Y: float32(sl.color[1]),
					Z: float32(sl.color[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(sl.emissive[0]),
					Y: float32(sl.emissive[1]),
					Z: float32(sl.emissive[2]),
				},
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
			},
		})
	}
	if len(parts) == 0 {
		return nil, mdstrReport{}, errors.New("gen mesh destroyer: generated empty mesh")
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("destroyer")
	if err := root.AddChild(node); err != nil {
		return nil, mdstrReport{}, fmt.Errorf("gen mesh destroyer: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"destroyer": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "destroyer",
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

	rep := mdstrReport{
		Style:     style,
		Width:     width,
		Depth:     depth,
		Height:    height,
		Turret:    turret,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: len(parts),
		BoundsMin: mdstrCleanVec3(bMin),
		BoundsMax: mdstrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdstrWriteGLB(outPath string, opts mdstrOptions) (mdstrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdstrReport{}, errors.New("gen mesh destroyer: output path is required")
	}

	built, rep, err := mdstrBuild(opts)
	if err != nil {
		return mdstrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdstrReport{}, fmt.Errorf("gen mesh destroyer: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdstrReport{}, fmt.Errorf("gen mesh destroyer: mkdir: %w", err)
	}
	if err := mdstrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdstrReport{}, fmt.Errorf("gen mesh destroyer: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mdstrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdestroyer-*.tmp")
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

func mdstrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}

// --- Lofted Flared-Bow Warship Hull ---

type mdstrHullStation struct {
	z      float64
	keelY  float64
	keelX  float64
	chineX float64
	chineY float64
	deckX  float64
	deckY  float64
}

// mdstrHullBeamFactor returns normalized half-beam [0..1] for u in [0 (stern) .. 1 (bow)].
func mdstrHullBeamFactor(u float64, style string) float64 {
	if u <= 0 {
		if style == "ww2" {
			return 0.56
		}
		return 0.68
	}
	if u >= 1 {
		return 0.0
	}
	// Stern run (u < 0.25) widens smoothly from transom to full midship beam.
	if u < 0.25 {
		t := u / 0.25
		transom := 0.68
		if style == "ww2" {
			transom = 0.56
		}
		return transom + (1.0-transom)*math.Sin(t*math.Pi*0.5)
	}
	// Parallel midbody (0.25 .. 0.62).
	if u < 0.62 {
		return 1.0
	}
	// Sharp flared bow entry (0.62 .. 1.0).
	t := (u - 0.62) / 0.38
	if style == "corvette" {
		return math.Pow(1.0-t, 1.15)
	}
	return math.Pow(1.0-t, 1.28)
}

func mdstrHullDeckY(u, baseDeckY, height float64, style string) float64 {
	sheer := 0.0
	if u > 0.60 {
		t := (u - 0.60) / 0.40
		sheerBoost := height * 0.065
		if style == "ww2" {
			sheerBoost = height * 0.085
		} else if style == "corvette" {
			sheerBoost = height * 0.04
		}
		sheer = sheerBoost * t * t
	}
	// Slight quarterdeck drop at aft for ww2.
	if style == "ww2" && u < 0.24 {
		t := (0.24 - u) / 0.24
		sheer -= height * 0.025 * t
	}
	return baseDeckY + sheer
}

// mdstrBuildHull constructs the lofted multi-material warship hull grounded at y=0 and returns the midship deck elevation.
func mdstrBuildHull(m *mdstrMats, style string, width, depth, height float64) float64 {
	halfW := width * 0.5
	halfD := depth * 0.5
	baseDeckY := math.Max(2.2, height*0.26)
	waterlineY := baseDeckY * 0.44

	const nSeg = 18
	stations := make([]mdstrHullStation, nSeg+1)
	for i := 0; i <= nSeg; i++ {
		u := float64(i) / float64(nSeg)
		z := -halfD + u*depth
		beam := mdstrHullBeamFactor(u, style)

		keelY := 0.0
		if u > 0.84 {
			t := (u - 0.84) / 0.16
			keelY = waterlineY * 0.55 * t * t
		} else if u < 0.10 {
			t := (0.10 - u) / 0.10
			keelY = waterlineY * 0.48 * t * t
		}

		keelX := halfW * 0.22 * beam
		if u > 0.78 {
			t := (u - 0.78) / 0.22
			keelX *= (1.0 - t)
		}

		chineX := halfW * 0.90 * beam
		deckX := halfW * beam
		if style == "stealth" {
			// Flared lower bow, subtle faceted tumblehome above the chine midships.
			if u < 0.72 {
				chineX = halfW * 0.98 * beam
				deckX = halfW * 0.91 * beam
			} else {
				chineX = halfW * 0.78 * beam
				deckX = halfW * 1.04 * beam
			}
		} else if style == "corvette" {
			// Aggressive wave-piercing tumblehome hull.
			chineX = halfW * 1.00 * beam
			deckX = halfW * 0.84 * beam
		} else {
			// Classic flared WWII bow.
			if u > 0.65 {
				t := (u - 0.65) / 0.35
				chineX = halfW * (0.86 - 0.18*t) * beam
				deckX = halfW * (1.0 + 0.10*t) * beam
			}
		}

		deckY := mdstrHullDeckY(u, baseDeckY, height, style)
		chineY := waterlineY + (deckY-baseDeckY)*0.25

		if i == nSeg {
			// Crisp stem bow knife-edge.
			keelX = 0
			chineX = 0
			deckX = 0
			keelY = waterlineY * 0.62
		}

		stations[i] = mdstrHullStation{
			z:      z,
			keelY:  keelY,
			keelX:  keelX,
			chineX: chineX,
			chineY: chineY,
			deckX:  deckX,
			deckY:  deckY,
		}
	}

	// Loft longitudinal bands between consecutive stations.
	for i := 0; i < nSeg; i++ {
		s0, s1 := stations[i], stations[i+1]
		dz := float32(s1.z - s0.z)

		// Keel bottom flat.
		k0L := math3d.Vec3{X: float32(-s0.keelX), Y: float32(s0.keelY), Z: float32(s0.z)}
		k0R := math3d.Vec3{X: float32(s0.keelX), Y: float32(s0.keelY), Z: float32(s0.z)}
		k1L := math3d.Vec3{X: float32(-s1.keelX), Y: float32(s1.keelY), Z: float32(s1.z)}
		k1R := math3d.Vec3{X: float32(s1.keelX), Y: float32(s1.keelY), Z: float32(s1.z)}

		c0L := math3d.Vec3{X: float32(-s0.chineX), Y: float32(s0.chineY), Z: float32(s0.z)}
		c0R := math3d.Vec3{X: float32(s0.chineX), Y: float32(s0.chineY), Z: float32(s0.z)}
		c1L := math3d.Vec3{X: float32(-s1.chineX), Y: float32(s1.chineY), Z: float32(s1.z)}
		c1R := math3d.Vec3{X: float32(s1.chineX), Y: float32(s1.chineY), Z: float32(s1.z)}

		d0L := math3d.Vec3{X: float32(-s0.deckX), Y: float32(s0.deckY), Z: float32(s0.z)}
		d0R := math3d.Vec3{X: float32(s0.deckX), Y: float32(s0.deckY), Z: float32(s0.z)}
		d1L := math3d.Vec3{X: float32(-s1.deckX), Y: float32(s1.deckY), Z: float32(s1.z)}
		d1R := math3d.Vec3{X: float32(s1.deckX), Y: float32(s1.deckY), Z: float32(s1.z)}

		// Bottom hull plating (normal -Y).
		mdstrAddQuad(m.antifouling, k0L, k0R, k1R, k1L, float32(width*0.25), dz)

		// Anti-fouling lower belt: port (-X) and starboard (+X).
		mdstrAddQuad(m.antifouling, k0L, k1L, c1L, c0L, dz, float32(waterlineY))
		mdstrAddQuad(m.antifouling, k1R, k0R, c0R, c1R, dz, float32(waterlineY))

		// Freeboard grey steel hull: port (-X) and starboard (+X).
		mdstrAddQuad(m.hullSteel, c0L, c1L, d1L, d0L, dz, float32(baseDeckY-waterlineY))
		mdstrAddQuad(m.hullSteel, c1R, c0R, d0R, d1R, dz, float32(baseDeckY-waterlineY))

		// Non-skid weather deck top (normal +Y).
		mdstrAddQuad(m.deckNonskid, d0L, d1L, d1R, d0R, dz, float32(width*0.5))
	}

	// Close stern transom at stations[0] (facing -Z).
	st := stations[0]
	skL := math3d.Vec3{X: float32(-st.keelX), Y: float32(st.keelY), Z: float32(st.z)}
	skR := math3d.Vec3{X: float32(st.keelX), Y: float32(st.keelY), Z: float32(st.z)}
	scL := math3d.Vec3{X: float32(-st.chineX), Y: float32(st.chineY), Z: float32(st.z)}
	scR := math3d.Vec3{X: float32(st.chineX), Y: float32(st.chineY), Z: float32(st.z)}
	sdL := math3d.Vec3{X: float32(-st.deckX), Y: float32(st.deckY), Z: float32(st.z)}
	sdR := math3d.Vec3{X: float32(st.deckX), Y: float32(st.deckY), Z: float32(st.z)}
	mdstrAddQuad(m.antifouling, skR, skL, scL, scR, float32(st.chineX*2), float32(st.chineY))
	mdstrAddQuad(m.hullSteel, scR, scL, sdL, sdR, float32(st.deckX*2), float32(st.deckY-st.chineY))

	// Twin stern rudders & propeller shafts under the stern overhang (above y=0).
	shaftY := math.Max(0.35, waterlineY*0.30)
	for _, side := range []float64{-1, 1} {
		sx := side * halfW * 0.24
		// Propeller shaft.
		mdstrAddCylinder(m.darkIron,
			math3d.Vec3{X: float32(sx), Y: float32(shaftY + 0.12), Z: float32(-halfD * 0.72)},
			math3d.Vec3{X: float32(sx), Y: float32(shaftY), Z: float32(-halfD * 0.90)},
			0.14, 0.12, 6)
		// Propeller hub & 4 blades.
		propZ := -halfD * 0.905
		mdstrAddCylinder(m.safety,
			math3d.Vec3{X: float32(sx), Y: float32(shaftY), Z: float32(propZ + 0.18)},
			math3d.Vec3{X: float32(sx), Y: float32(shaftY), Z: float32(propZ - 0.18)},
			0.18, 0.10, 6)
		bladeR := math.Min(shaftY*0.75, width*0.045)
		for b := 0; b < 4; b++ {
			ang := float64(b) * math.Pi * 0.5
			bx := sx + math.Cos(ang)*bladeR*0.55
			by := shaftY + math.Sin(ang)*bladeR*0.55
			mdstrAddBoxRot(m.safety, bx, by, propZ, bladeR*0.9, 0.08, 0.22, 0.25, 0, ang)
		}
		// Rudder blade aft of propeller.
		rudderH := math.Min(waterlineY*0.60, shaftY*1.45)
		rudderY := math.Max(rudderH*0.5+0.12, shaftY+0.20)
		mdstrAddBox(m.antifouling, sx, rudderY, -halfD*0.955, 0.16, rudderH, math.Max(0.8, depth*0.016))
	}

	// Bow anchors & hawse bolsters on port and starboard bow cheeks.
	anchorU := 0.84
	anchorZ := -halfD + anchorU*depth
	anchorBeam := mdstrHullBeamFactor(anchorU, style) * halfW * 0.95
	anchorY := mdstrHullDeckY(anchorU, baseDeckY, height, style) - (baseDeckY-waterlineY)*0.32
	for _, side := range []float64{-1, 1} {
		ax := side * (anchorBeam + 0.12)
		mdstrAddBox(m.darkIron, ax, anchorY, anchorZ, 0.26, 0.72, 0.42)
		mdstrAddBox(m.darkIron, ax+side*0.06, anchorY-0.28, anchorZ, 0.18, 0.28, 0.76)
	}

	// Forecastle V-shaped wave breaker ahead of the forward deck gun.
	wbU := 0.80
	wbZ := -halfD + wbU*depth
	wbY := mdstrHullDeckY(wbU, baseDeckY, height, style)
	wbW := mdstrHullBeamFactor(wbU, style) * halfW * 0.72
	for _, side := range []float64{-1, 1} {
		p0 := math3d.Vec3{X: 0, Y: float32(wbY + 0.36), Z: float32(wbZ + depth*0.032)}
		p1 := math3d.Vec3{X: float32(side * wbW), Y: float32(wbY + 0.26), Z: float32(wbZ - depth*0.018)}
		mdstrAddStrut(m.hullSteel, p0, p1, 0.16)
	}

	// Bow jackstaff & deck perimeter safety railings.
	bowTipY := stations[nSeg].deckY
	mdstrAddCylinder(m.darkIron,
		math3d.Vec3{X: 0, Y: float32(bowTipY), Z: float32(halfD - 0.65)},
		math3d.Vec3{X: 0, Y: float32(bowTipY + math.Max(1.6, height*0.10)), Z: float32(halfD - 0.55)},
		0.06, 0.03, 6)

	railH := math.Max(0.75, height*0.045)
	for _, side := range []float64{-1, 1} {
		for i := 1; i < nSeg-1; i += 2 {
			s0, s1 := stations[i], stations[i+2]
			p0 := math3d.Vec3{X: float32(side * (s0.deckX - 0.18)), Y: float32(s0.deckY), Z: float32(s0.z)}
			p1 := math3d.Vec3{X: float32(side * (s1.deckX - 0.18)), Y: float32(s1.deckY), Z: float32(s1.z)}
			mdstrAddRailingRun(m.darkIron, m.darkIron, p0, p1, railH, 3)
		}
	}

	return baseDeckY
}

// --- Style 1: Modern Stealth Guided-Missile Destroyer ---

func mdstrBuildStealth(m *mdstrMats, rng *mdstrRNG, width, depth, height, deckY, turretRad float64, lit bool) {
	halfW := width * 0.5
	halfD := depth * 0.5
	superH := math.Max(3.6, height-deckY)
	winSub := m.bridgeGlass
	if lit {
		winSub = m.bridgeGlow
	}

	// 1. Forward rotatable stealth 127mm deck gun cupola.
	gunU := 0.72
	gunZ := -halfD + gunU*depth
	gunY := mdstrHullDeckY(gunU, deckY, height, "stealth")
	mdstrAddTurret(m, "stealth", 0, gunY, gunZ, math.Min(width*0.18, depth*0.032), turretRad, lit)

	// 2. Forward Vertical Launch System (VLS) missile deck grid (4x8 armored hatch matrix).
	vlsFwdZ := halfD * 0.25
	vlsFwdY := mdstrHullDeckY(0.625, deckY, height, "stealth")
	mdstrAddVLSGrid(m, 0, vlsFwdY, vlsFwdZ, width*0.36, depth*0.11, 4, 6)

	// 3. Stepped faceted radar-absorbent tumblehome bridge superstructure.
	bridgeZ := halfD * 0.04
	tier1W := width * 0.66
	tier1D := depth * 0.24
	tier1H := superH * 0.26
	mdstrAddTaperedBox(m.hullSteel, 0, deckY, bridgeZ, tier1W, tier1D, tier1W*0.86, tier1D*0.92, tier1H)

	// Tier 2: Octagonal phased-array radar deckhouse (AEGIS SPY-6 style).
	tier2Y := deckY + tier1H
	tier2W := tier1W * 0.76
	tier2D := tier1D * 0.68
	tier2H := superH * 0.24
	tier2Z := bridgeZ + tier1D*0.06
	mdstrAddTaperedBox(m.hullSteel, 0, tier2Y, tier2Z, tier2W, tier2D, tier2W*0.84, tier2D*0.86, tier2H)

	// Four flush octagonal phased-array radar panels on the angled superstructure faces.
	panelS := math.Min(tier2W*0.34, tier2H*0.58)
	panelY := tier2Y + tier2H*0.52
	for _, side := range []float64{-1, 1} {
		// Forward-canted faces.
		mdstrAddBoxRot(m.deckMarking, side*tier2W*0.38, panelY, tier2Z+tier2D*0.34, panelS, panelS*0.85, 0.14, -0.14, side*0.42, 0)
		// Aft-canted faces.
		mdstrAddBoxRot(m.deckMarking, side*tier2W*0.38, panelY, tier2Z-tier2D*0.34, panelS, panelS*0.85, 0.14, 0.14, -side*0.42, 0)
	}

	// Tier 3: Panoramic bridge pilothouse & bridge wings.
	tier3Y := tier2Y + tier2H
	tier3W := tier2W * 0.78
	tier3D := tier2D * 0.56
	tier3H := superH * 0.14
	tier3Z := tier2Z + tier2D*0.10
	mdstrAddTaperedBox(m.hullSteel, 0, tier3Y, tier3Z, tier3W, tier3D, tier3W*0.90, tier3D*0.90, tier3H)

	// Bridge wings extending port and starboard.
	wingSpan := width * 0.74
	wingY := tier3Y + tier3H*0.32
	mdstrAddBox(m.hullSteel, 0, wingY, tier3Z+tier3D*0.08, wingSpan, tier3H*0.46, tier3D*0.36)

	// Panoramic wrap-around bridge windows.
	winY := tier3Y + tier3H*0.58
	winH := tier3H * 0.36
	mdstrAddBox(winSub, 0, winY, tier3Z+tier3D*0.48, tier3W*0.74, winH, 0.16)
	for _, side := range []float64{-1, 1} {
		mdstrAddBox(winSub, side*(tier3W*0.46), winY, tier3Z+tier3D*0.12, 0.16, winH, tier3D*0.56)
	}

	// 4. Integrated stealth pyramid mast with radar panels, comms domes & navigation lights.
	mastBaseY := tier3Y + tier3H
	mastH := superH * 0.36
	mastZ := tier3Z - tier3D*0.12
	mdstrAddTaperedBox(m.hullSteel, 0, mastBaseY, mastZ, tier3W*0.44, tier3D*0.48, tier3W*0.12, tier3D*0.14, mastH*0.76)

	// Upper stealth spire & yardarms.
	spireY := mastBaseY + mastH*0.76
	mdstrAddCylinder(m.darkIron,
		math3d.Vec3{X: 0, Y: float32(spireY), Z: float32(mastZ)},
		math3d.Vec3{X: 0, Y: float32(mastBaseY + mastH), Z: float32(mastZ)},
		0.22, 0.08, 6)
	yardY := mastBaseY + mastH*0.52
	yardSpan := width * 0.42
	mdstrAddBox(m.darkIron, 0, yardY, mastZ, yardSpan, 0.16, 0.18)

	// Rotating X-band navigation radar bar on forward mast platform.
	radarYaw := rng.rangeFloat(-0.35, 0.35)
	radarY := mastBaseY + mastH*0.42
	mdstrAddBox(m.hullSteel, 0, radarY-0.25, mastZ+tier3D*0.26, 0.55, 0.50, 0.55)
	mdstrAddBoxRot(m.deckMarking, 0, radarY+0.12, mastZ+tier3D*0.26, math.Max(1.6, width*0.22), 0.24, 0.28, 0, radarYaw, 0)

	// Dual white SATCOM radomes flanking the mast base.
	domeR := math.Max(0.45, width*0.055)
	for _, side := range []float64{-1, 1} {
		mdstrAddDome(m.deckMarking, side*tier3W*0.36, mastBaseY+0.12, tier3Z-tier3D*0.24, domeR, 10)
	}

	// 5. Twin angled stealth exhaust funnels.
	funnelBaseW := width * 0.38
	funnelD := depth * 0.075
	funnelH := superH * 0.34
	for idx, fz := range []float64{-halfD * 0.14, -halfD * 0.34} {
		fw := funnelBaseW * (1.0 - float64(idx)*0.08)
		mdstrAddTaperedBox(m.hullSteel, 0, deckY+tier1H*0.65, fz, fw, funnelD, fw*0.76, funnelD*0.72, funnelH)
		// Dark louvered IR-suppressed exhaust cap.
		capY := deckY + tier1H*0.65 + funnelH
		mdstrAddBox(m.darkIron, 0, capY+0.16, fz-0.12, fw*0.72, 0.32, funnelD*0.64)
	}

	// Midship deckhouse linking bridge to aft hangar.
	midZ := -halfD * 0.24
	midD := depth * 0.34
	mdstrAddTaperedBox(m.hullSteel, 0, deckY, midZ, tier1W*0.86, midD, tier1W*0.76, midD*0.96, tier1H*0.78)

	// 6. Midship angled anti-ship missile canisters, torpedo launchers & RHIB lifeboats.
	missileZ := -halfD * 0.24
	missileY := deckY + tier1H*0.78
	for _, side := range []float64{-1, 1} {
		for k := 0; k < 4; k++ {
			cz := missileZ + (float64(k)-1.5)*0.62
			p0 := math3d.Vec3{X: float32(side * tier1W * 0.14), Y: float32(missileY + 0.25), Z: float32(cz)}
			p1 := math3d.Vec3{X: float32(side * tier1W * 0.42), Y: float32(missileY + 1.35), Z: float32(cz)}
			mdstrAddCylinder(m.darkIron, p0, p1, 0.22, 0.22, 6)
		}
		// Midship triple torpedo tube cluster.
		torpZ := -halfD * 0.06
		for t := -1; t <= 1; t++ {
			ty := deckY + 0.55
			if t == 0 {
				ty += 0.22
			}
			tz := torpZ + float64(t)*0.28
			mdstrAddCylinder(m.darkIron,
				math3d.Vec3{X: float32(side * (halfW*0.72 - 0.5)), Y: float32(ty), Z: float32(tz)},
				math3d.Vec3{X: float32(side * (halfW*0.72 + 0.6)), Y: float32(ty), Z: float32(tz)},
				0.14, 0.14, 6)
		}
		// RHIB lifeboat tucked in midship boat bay.
		boatZ := -halfD * 0.36
		mdstrAddLifeboat(m, side*halfW*0.66, deckY+0.85, boatZ, depth*0.065, width*0.14, true)
	}

	// 7. Aft helicopter hangar with twin bay doors, aft VLS, CIWS dome & marked helipad flight deck.
	hangarZ := -halfD * 0.50
	hangarW := width * 0.62
	hangarD := depth * 0.18
	hangarH := tier1H * 0.92
	mdstrAddTaperedBox(m.hullSteel, 0, deckY, hangarZ, hangarW, hangarD, hangarW*0.88, hangarD*0.92, hangarH)

	// Twin recessed hangar bay doors facing aft (-Z).
	doorZ := hangarZ - hangarD*0.49
	for _, side := range []float64{-1, 1} {
		mdstrAddBox(m.darkIron, side*hangarW*0.21, deckY+hangarH*0.42, doorZ, hangarW*0.32, hangarH*0.74, 0.18)
	}
	// Aft VLS cell block atop forward hangar roof & CIWS point-defense gun atop aft roof.
	mdstrAddVLSGrid(m, 0, deckY+hangarH, hangarZ+hangarD*0.18, hangarW*0.52, hangarD*0.34, 4, 4)
	mdstrAddCIWS(m, 0, deckY+hangarH, hangarZ-hangarD*0.28, math.Max(0.45, width*0.055))

	// Helicopter flight deck markings at stern.
	heliZ := -halfD * 0.78
	heliY := deckY + 0.06
	heliR := math.Min(width*0.32, depth*0.095)
	mdstrAddHelipadMarkings(m, 0, heliY, heliZ, heliR)

	// 8. Navigation lights & deck floodlights when lit.
	if lit {
		mdstrAddNavAndFloodLights(m, wingSpan*0.5, wingY+0.35, tier3Z+tier3D*0.08,
			mastBaseY+mastH+0.15, mastZ, heliZ, deckY+hangarH*0.88, doorZ-0.12, hangarW*0.42)
	}
}

// --- Style 2: WWII Twin-Funnel Fleet Destroyer ---

func mdstrBuildWW2(m *mdstrMats, rng *mdstrRNG, width, depth, height, deckY, turretRad float64, lit bool) {
	halfW := width * 0.5
	halfD := depth * 0.5
	superH := math.Max(3.6, height-deckY)
	winSub := m.bridgeGlass
	if lit {
		winSub = m.bridgeGlow
	}

	// 1. Fore twin-barrel main turret (aimed by -turret) + superfiring B-turret.
	gunAU := 0.74
	gunAZ := -halfD + gunAU*depth
	gunAY := mdstrHullDeckY(gunAU, deckY, height, "ww2")
	turretScale := math.Min(width*0.20, depth*0.034)
	mdstrAddTurret(m, "ww2", 0, gunAY, gunAZ, turretScale, turretRad, lit)

	// Raised barbette deckhouse for superfiring B-turret.
	bDeckZ := halfD * 0.34
	bDeckH := superH * 0.14
	mdstrAddBox(m.hullSteel, 0, deckY+bDeckH*0.5, bDeckZ, width*0.44, bDeckH, depth*0.09)
	mdstrAddTurret(m, "ww2", 0, deckY+bDeckH, bDeckZ+depth*0.01, turretScale*0.96, turretRad*0.5, lit)

	// 2. Classic stepped WWII bridge house with open wings & gun director cupola.
	bridgeZ := halfD * 0.16
	b1W := width * 0.58
	b1D := depth * 0.14
	b1H := superH * 0.24
	mdstrAddBox(m.hullSteel, 0, deckY+b1H*0.5, bridgeZ, b1W, b1H, b1D)

	b2Y := deckY + b1H
	b2W := b1W * 0.76
	b2D := b1D * 0.74
	b2H := superH * 0.18
	mdstrAddBox(m.hullSteel, 0, b2Y+b2H*0.5, bridgeZ+b1D*0.08, b2W, b2H, b2D)

	// Open bridge wings.
	wingSpan := width * 0.78
	wingY := b2Y + b2H*0.35
	mdstrAddBox(m.hullSteel, 0, wingY, bridgeZ+b1D*0.14, wingSpan, b2H*0.44, b2D*0.34)

	// Bridge pilothouse windows.
	winY := b2Y + b2H*0.64
	mdstrAddBox(winSub, 0, winY, bridgeZ+b1D*0.08+b2D*0.50+0.04, b2W*0.78, b2H*0.30, 0.14)
	for _, side := range []float64{-1, 1} {
		mdstrAddBox(winSub, side*(b2W*0.50+0.04), winY, bridgeZ+b1D*0.08, 0.14, b2H*0.30, b2D*0.56)
	}

	// Mk-37 gun fire-control director atop the bridge roof.
	dirBaseY := b2Y + b2H
	mdstrAddCylinder(m.hullSteel,
		math3d.Vec3{X: 0, Y: float32(dirBaseY), Z: float32(bridgeZ + b1D*0.12)},
		math3d.Vec3{X: 0, Y: float32(dirBaseY + superH*0.12), Z: float32(bridgeZ + b1D*0.12)},
		b2W*0.24, b2W*0.22, 10)
	// Rangefinder side ears.
	mdstrAddBox(m.darkIron, 0, dirBaseY+superH*0.08, bridgeZ+b1D*0.12, b2W*0.72, 0.24, 0.28)

	// 3. Classic WWII lattice tripod mast with crow's nest & air-search radar.
	mastBaseY := dirBaseY
	mastZ := bridgeZ - b1D*0.18
	mastTopY := deckY + superH
	legSpread := b2W * 0.34
	topPt := math3d.Vec3{X: 0, Y: float32(mastTopY - superH*0.10), Z: float32(mastZ)}
	legs := []math3d.Vec3{
		{X: 0, Y: float32(mastBaseY), Z: float32(mastZ + legSpread*0.9)},
		{X: float32(-legSpread), Y: float32(mastBaseY), Z: float32(mastZ - legSpread*0.8)},
		{X: float32(legSpread), Y: float32(mastBaseY), Z: float32(mastZ - legSpread*0.8)},
	}
	for _, lp := range legs {
		mdstrAddStrut(m.hullSteel, lp, topPt, 0.12)
	}
	// Lattice cross-braces on the tripod mast.
	for k := 1; k <= 3; k++ {
		f := float64(k) / 4.0
		pts := make([]math3d.Vec3, 3)
		for i, lp := range legs {
			pts[i] = math3d.Vec3{
				X: lp.X + float32(f)*(topPt.X-lp.X),
				Y: lp.Y + float32(f)*(topPt.Y-lp.Y),
				Z: lp.Z + float32(f)*(topPt.Z-lp.Z),
			}
		}
		for i := 0; i < 3; i++ {
			mdstrAddStrut(m.darkIron, pts[i], pts[(i+1)%3], 0.06)
		}
	}
	// Topmast pole, yardarm & mattress radar frame.
	mdstrAddCylinder(m.darkIron, topPt, math3d.Vec3{X: 0, Y: float32(mastTopY), Z: float32(mastZ)}, 0.11, 0.05, 6)
	mdstrAddBox(m.darkIron, 0, mastTopY-superH*0.18, mastZ, width*0.46, 0.14, 0.14)
	radarYaw := rng.rangeFloat(-0.4, 0.4)
	mdstrAddBoxRot(m.darkIron, 0, mastTopY-superH*0.06, mastZ, math.Max(1.8, width*0.24), math.Max(0.9, superH*0.08), 0.16, 0, radarYaw, 0)

	// 4. Twin classic upright fleet destroyer stacks with black caps.
	stackH := superH * 0.42
	stackR := math.Min(width*0.16, depth*0.032)
	for _, sz := range []float64{-halfD * 0.04, -halfD * 0.34} {
		// Funnel base casing.
		mdstrAddBox(m.hullSteel, 0, deckY+b1H*0.30, sz, stackR*2.4, b1H*0.60, stackR*3.4)
		// Slightly raked cylindrical stack body.
		p0 := math3d.Vec3{X: 0, Y: float32(deckY + b1H*0.55), Z: float32(sz)}
		p1 := math3d.Vec3{X: 0, Y: float32(deckY + b1H*0.55 + stackH), Z: float32(sz - 0.55)}
		mdstrAddCylinder(m.hullSteel, p0, p1, stackR*1.05, stackR*0.92, 12)
		// Black funnel cap band.
		p2 := math3d.Vec3{X: 0, Y: float32(deckY + b1H*0.55 + stackH + 0.55), Z: float32(sz - 0.65)}
		mdstrAddCylinder(m.darkIron, p1, p2, stackR*0.94, stackR*0.90, 12)
	}

	// 5. Midship quintuple torpedo tubes between the funnels & flanking lifeboats on davits.
	torpZ := -halfD * 0.19
	mdstrAddCylinder(m.hullSteel,
		math3d.Vec3{X: 0, Y: float32(deckY), Z: float32(torpZ)},
		math3d.Vec3{X: 0, Y: float32(deckY + 0.55), Z: float32(torpZ)},
		width*0.14, width*0.14, 10)
	torpYaw := rng.rangeFloat(-0.25, 0.25)
	for t := -2; t <= 2; t++ {
		offX := float64(t) * 0.34
		cx := offX * math.Cos(torpYaw)
		cz := torpZ - offX*math.Sin(torpYaw)
		tubeLen := math.Max(3.6, depth*0.068)
		mdstrAddBoxRot(m.darkIron, cx, deckY+0.92, cz, 0.26, 0.26, tubeLen, 0, torpYaw, 0)
	}

	// Port and starboard lifeboats slung on davits + midship AA gun tubs.
	for _, side := range []float64{-1, 1} {
		boatZ := -halfD * 0.08
		mdstrAddLifeboat(m, side*halfW*0.72, deckY+1.35, boatZ, depth*0.072, width*0.14, false)
		// Twin curved davit arms per lifeboat.
		for _, dz := range []float64{-depth * 0.028, depth * 0.028} {
			mdstrAddBox(m.darkIron, side*halfW*0.66, deckY+0.95, boatZ+dz, 0.16, 1.9, 0.16)
			mdstrAddBox(m.darkIron, side*halfW*0.74, deckY+1.85, boatZ+dz, 0.65, 0.14, 0.16)
		}
		// Waist AA gun tub.
		tubZ := -halfD * 0.44
		mdstrAddCylinder(m.hullSteel,
			math3d.Vec3{X: float32(side * halfW * 0.56), Y: float32(deckY), Z: float32(tubZ)},
			math3d.Vec3{X: float32(side * halfW * 0.56), Y: float32(deckY + 0.95), Z: float32(tubZ)},
			width*0.11, width*0.11, 10)
		mdstrAddBox(m.darkIron, side*halfW*0.56, deckY+1.18, tubZ, 0.35, 0.42, 1.45)
	}

	// 6. Aft deckhouse, aft twin-barrel turret (facing stern) & depth-charge racks.
	aftHouseZ := -halfD * 0.56
	aftHouseW := width * 0.48
	aftHouseD := depth * 0.14
	aftHouseH := b1H * 0.72
	mdstrAddBox(m.hullSteel, 0, deckY+aftHouseH*0.5, aftHouseZ, aftHouseW, aftHouseH, aftHouseD)
	// Aft twin-barrel turret aimed toward stern (-Z).
	mdstrAddTurret(m, "ww2", 0, deckY+aftHouseH, aftHouseZ-aftHouseD*0.18, turretScale*0.95, math.Pi-turretRad*0.4, lit)

	// Stern depth-charge racks (port & starboard rails with stacked depth-charge drums).
	dcZ := -halfD * 0.86
	dcY := mdstrHullDeckY(0.07, deckY, height, "ww2")
	for _, side := range []float64{-1, 1} {
		rx := side * halfW * 0.32
		mdstrAddBox(m.darkIron, rx, dcY+0.32, dcZ, 0.95, 0.64, depth*0.075)
		for k := 0; k < 4; k++ {
			kz := dcZ - depth*0.028 + float64(k)*(depth*0.018)
			mdstrAddCylinder(m.safety,
				math3d.Vec3{X: float32(rx - 0.32), Y: float32(dcY + 0.42), Z: float32(kz)},
				math3d.Vec3{X: float32(rx + 0.32), Y: float32(dcY + 0.42), Z: float32(kz)},
				0.24, 0.24, 8)
		}
	}

	// 7. Navigation lights & deck floodlights when lit.
	if lit {
		mdstrAddNavAndFloodLights(m, wingSpan*0.5, wingY+0.32, bridgeZ+b1D*0.14,
			mastTopY+0.12, mastZ, -halfD*0.76, deckY+aftHouseH*0.82, aftHouseZ-aftHouseD*0.52, aftHouseW*0.38)
	}
}

// --- Style 3: Futuristic Railgun Naval Corvette ---

func mdstrBuildCorvette(m *mdstrMats, rng *mdstrRNG, width, depth, height, deckY, turretRad float64, lit bool) {
	halfW := width * 0.5
	halfD := depth * 0.5
	superH := math.Max(3.6, height-deckY)
	winSub := m.bridgeGlass
	if lit {
		winSub = m.bridgeGlow
	}

	// 1. Sleek forward twin-rail electromagnetic railgun turret (aimed by -turret).
	gunU := 0.72
	gunZ := -halfD + gunU*depth
	gunY := mdstrHullDeckY(gunU, deckY, height, "corvette")
	mdstrAddTurret(m, "corvette", 0, gunY, gunZ, math.Min(width*0.19, depth*0.034), turretRad, lit)

	// Flush forward stealth VLS launcher bays.
	vlsZ := halfD * 0.28
	vlsY := mdstrHullDeckY(0.64, deckY, height, "corvette")
	mdstrAddVLSGrid(m, 0, vlsY, vlsZ, width*0.34, depth*0.095, 4, 4)

	// 2. Low-observable faceted stealth prism superstructure with sharp chines.
	superZ := -halfD * 0.06
	s1W := width * 0.74
	s1D := depth * 0.52
	s1H := superH * 0.28
	mdstrAddTaperedBox(m.hullSteel, 0, deckY, superZ, s1W, s1D, s1W*0.76, s1D*0.86, s1H)

	// Stepped stealth command citadel with continuous cyan-accented panoramic bridge strip.
	s2Y := deckY + s1H
	s2W := s1W * 0.68
	s2D := s1D * 0.44
	s2H := superH * 0.24
	s2Z := superZ + s1D*0.14
	mdstrAddTaperedBox(m.hullSteel, 0, s2Y, s2Z, s2W, s2D, s2W*0.72, s2D*0.76, s2H)

	// Continuous wrap-around glowing cyan bridge visor strip (or dark armored glass if unlit).
	visorY := s2Y + s2H*0.54
	visorH := s2H * 0.24
	mdstrAddBox(winSub, 0, visorY, s2Z+s2D*0.44, s2W*0.76, visorH, 0.18)
	for _, side := range []float64{-1, 1} {
		mdstrAddBox(winSub, side*(s2W*0.42), visorY, s2Z+s2D*0.06, 0.18, visorH, s2D*0.66)
		// Recessed stealth sensor pods along superstructure flanks.
		podZ := superZ - s1D*0.08
		mdstrAddTaperedBox(m.darkIron, side*s1W*0.42, deckY+s1H*0.35, podZ, width*0.10, depth*0.14, width*0.06, depth*0.11, s1H*0.42)
		if lit {
			mdstrAddBox(m.bridgeGlow, side*(s1W*0.46), deckY+s1H*0.56, podZ, 0.08, 0.14, depth*0.10)
		}
	}

	// 3. Swept-back stealth blade mast with phased-array sensor pods & comms fin.
	mastBaseY := s2Y + s2H
	mastH := superH * 0.48
	mastZ := s2Z - s2D*0.14
	mdstrAddTaperedBox(m.hullSteel, 0, mastBaseY, mastZ, s2W*0.32, s2D*0.42, s2W*0.08, s2D*0.16, mastH*0.78)
	// Swept dorsal sensor blade fin.
	mdstrAddBoxRot(m.darkIron, 0, mastBaseY+mastH*0.82, mastZ-0.35, 0.24, mastH*0.34, s2D*0.26, -0.22, 0, 0)

	// Recessed lateral sensor wings on the blade mast.
	wingSpan := width * 0.56
	wingY := mastBaseY + mastH*0.44
	mdstrAddBox(m.hullSteel, 0, wingY, mastZ, wingSpan, 0.22, 0.85)
	// Rotating stealth radar bar.
	radarYaw := rng.rangeFloat(-0.30, 0.30)
	mdstrAddBoxRot(m.deckMarking, 0, mastBaseY+mastH*0.60, mastZ+0.35, math.Max(1.5, width*0.20), 0.20, 0.24, 0, radarYaw, 0)

	// 4. Twin flush angled thermal-vent exhaust nacelles integrated into midship spine.
	for _, side := range []float64{-1, 1} {
		nx := side * s1W * 0.22
		nz := superZ - s1D*0.22
		mdstrAddTaperedBox(m.darkIron, nx, s2Y-0.15, nz, s1W*0.18, depth*0.11, s1W*0.12, depth*0.08, superH*0.16)
		if lit {
			mdstrAddBox(m.bridgeGlow, nx, s2Y+superH*0.06, nz-depth*0.048, s1W*0.10, 0.14, 0.12)
		}
		// Enclosed stealth interceptor/lifeboat pods in midship alcoves.
		mdstrAddLifeboat(m, side*halfW*0.64, deckY+0.68, superZ-s1D*0.14, depth*0.062, width*0.12, true)
	}

	// 5. Aft stealth hangar bay doors, point-defense turret & helipad flight deck.
	hangarRearZ := superZ - s1D*0.48
	for _, side := range []float64{-1, 1} {
		mdstrAddBox(m.darkIron, side*s1W*0.18, deckY+s1H*0.42, hangarRearZ, s1W*0.28, s1H*0.72, 0.18)
	}
	mdstrAddCIWS(m, 0, s2Y, superZ-s1D*0.36, math.Max(0.42, width*0.052))

	heliZ := -halfD * 0.78
	heliY := deckY + 0.06
	heliR := math.Min(width*0.30, depth*0.095)
	mdstrAddHelipadMarkings(m, 0, heliY, heliZ, heliR)

	// 6. Navigation lights & deck floodlights when lit.
	if lit {
		mdstrAddNavAndFloodLights(m, wingSpan*0.5, wingY+0.24, mastZ,
			mastBaseY+mastH+0.12, mastZ-0.35, heliZ, deckY+s1H*0.84, hangarRearZ-0.12, s1W*0.36)
	}
}

// --- Shared Naval Sub-Assemblies ---

func mdstrAddTurret(m *mdstrMats, style string, cx, baseY, cz, scale, yawRad float64, lit bool) {
	// Circular barbette base anchored to deck.
	barbetteH := math.Max(0.35, scale*0.36)
	barbetteR := scale * 0.62
	mdstrAddCylinder(m.hullSteel,
		math3d.Vec3{X: float32(cx), Y: float32(baseY), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(baseY + barbetteH), Z: float32(cz)},
		barbetteR, barbetteR*0.96, 12)

	turretY := baseY + barbetteH
	sinY, cosY := math.Sin(yawRad), math.Cos(yawRad)
	toWorld := func(lx, ly, lz float64) math3d.Vec3 {
		wx := cx + lx*cosY + lz*sinY
		wz := cz - lx*sinY + lz*cosY
		return math3d.Vec3{X: float32(wx), Y: float32(turretY + ly), Z: float32(wz)}
	}

	switch style {
	case "stealth":
		// Faceted stealth gun cupola (5-inch Mk-45 style).
		h := scale * 0.76
		mdstrAddBoxRot(m.hullSteel, cx, turretY+h*0.46, cz, scale*1.05, h*0.92, scale*1.45, 0, yawRad, 0)
		// Sloped stealth roof bevel.
		mdstrAddBoxRot(m.hullSteel, cx, turretY+h*0.92, cz, scale*0.78, h*0.24, scale*1.10, 0, yawRad, 0)
		// Single elevated naval gun barrel.
		p0 := toWorld(0, h*0.55, scale*0.58)
		p1 := toWorld(0, h*0.84, scale*2.35)
		mdstrAddCylinder(m.darkIron, p0, p1, scale*0.11, scale*0.075, 8)
		// Muzzle brake collar.
		p2 := toWorld(0, h*0.86, scale*2.48)
		mdstrAddCylinder(m.darkIron, p1, p2, scale*0.10, scale*0.095, 8)

	case "ww2":
		// Classic enclosed twin-barrel destroyer turret.
		h := scale * 0.80
		mdstrAddBoxRot(m.hullSteel, cx, turretY+h*0.50, cz, scale*1.28, h, scale*1.52, 0, yawRad, 0)
		// Side rangefinder ears.
		earL := toWorld(-scale*0.74, h*0.58, -scale*0.15)
		earR := toWorld(scale*0.74, h*0.58, -scale*0.15)
		mdstrAddCylinder(m.darkIron, earL, earR, scale*0.11, scale*0.11, 6)
		// Twin parallel elevated barrels.
		for _, side := range []float64{-1, 1} {
			lx := side * scale * 0.26
			p0 := toWorld(lx, h*0.54, scale*0.64)
			p1 := toWorld(lx, h*0.86, scale*2.38)
			mdstrAddCylinder(m.darkIron, p0, p1, scale*0.10, scale*0.072, 8)
		}

	case "corvette":
		// Sleek low-observable twin-rail electromagnetic cannon turret.
		h := scale * 0.68
		mdstrAddBoxRot(m.hullSteel, cx, turretY+h*0.44, cz, scale*1.12, h*0.86, scale*1.62, 0, yawRad, 0)
		// Twin parallel rectangular electromagnetic rails with glowing cyan capacitor core.
		for _, side := range []float64{-1, 1} {
			lx := side * scale * 0.24
			p0 := toWorld(lx, h*0.52, scale*0.60)
			p1 := toWorld(lx, h*0.74, scale*2.65)
			mdstrAddStrut(m.darkIron, p0, p1, scale*0.085)
		}
		if lit {
			c0 := toWorld(0, h*0.52, scale*0.68)
			c1 := toWorld(0, h*0.72, scale*2.42)
			mdstrAddStrut(m.bridgeGlow, c0, c1, scale*0.045)
		}
	}
}

func mdstrAddVLSGrid(m *mdstrMats, cx, deckY, cz, spanW, spanD float64, cols, rows int) {
	// Raised armored VLS coaming frame.
	mdstrAddBox(m.hullSteel, cx, deckY+0.14, cz, spanW+0.36, 0.28, spanD+0.36)
	cellW := spanW / float64(cols)
	cellD := spanD / float64(rows)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			x := cx - spanW*0.5 + (float64(c)+0.5)*cellW
			z := cz - spanD*0.5 + (float64(r)+0.5)*cellD
			mdstrAddBox(m.darkIron, x, deckY+0.31, z, cellW*0.84, 0.08, cellD*0.84)
		}
	}
}

func mdstrAddCIWS(m *mdstrMats, cx, baseY, cz, rad float64) {
	mdstrAddCylinder(m.hullSteel,
		math3d.Vec3{X: float32(cx), Y: float32(baseY), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(baseY + rad*1.1), Z: float32(cz)},
		rad*0.85, rad*0.75, 8)
	// Iconic white radome cylinder/cap.
	mdstrAddCylinder(m.deckMarking,
		math3d.Vec3{X: float32(cx), Y: float32(baseY + rad*1.1), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(baseY + rad*2.3), Z: float32(cz)},
		rad*0.55, rad*0.48, 8)
	mdstrAddDome(m.deckMarking, cx, baseY+rad*2.25, cz, rad*0.48, 8)
	// Rotary gatling barrel cluster facing aft.
	mdstrAddCylinder(m.darkIron,
		math3d.Vec3{X: float32(cx), Y: float32(baseY + rad*1.25), Z: float32(cz - rad*0.5)},
		math3d.Vec3{X: float32(cx), Y: float32(baseY + rad*1.45), Z: float32(cz - rad*2.1)},
		rad*0.14, rad*0.10, 6)
}

func mdstrAddLifeboat(m *mdstrMats, cx, cy, cz, length, beam float64, rhib bool) {
	hullSub := m.deckMarking
	trimSub := m.safety
	if rhib {
		hullSub = m.darkIron
		trimSub = m.safety
	}
	mdstrAddBox(hullSub, cx, cy, cz, beam*0.82, beam*0.42, length*0.82)
	mdstrAddBox(trimSub, cx, cy+beam*0.24, cz, beam*0.92, beam*0.18, length*0.88)
}

func mdstrAddHelipadMarkings(m *mdstrMats, cx, y, cz, radius float64) {
	if radius < 1.0 {
		radius = 1.0
	}
	// Landing circle perimeter segments.
	const segs = 16
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		p0 := math3d.Vec3{X: float32(cx + math.Cos(a0)*radius), Y: float32(y), Z: float32(cz + math.Sin(a0)*radius)}
		p1 := math3d.Vec3{X: float32(cx + math.Cos(a1)*radius), Y: float32(y), Z: float32(cz + math.Sin(a1)*radius)}
		mdstrAddStrut(m.deckMarking, p0, p1, 0.10)
	}
	// Center "H" landing symbol.
	hHalf := radius * 0.42
	barW := math.Max(0.18, radius*0.09)
	mdstrAddBox(m.deckMarking, cx-hHalf*0.65, y+0.02, cz, barW, 0.04, hHalf*1.6)
	mdstrAddBox(m.deckMarking, cx+hHalf*0.65, y+0.02, cz, barW, 0.04, hHalf*1.6)
	mdstrAddBox(m.deckMarking, cx, y+0.02, cz, hHalf*1.3, 0.04, barW)
}

func mdstrAddNavAndFloodLights(m *mdstrMats, wingX, wingY, wingZ, mastTopY, mastZ, heliZ, floodY, floodZ, floodX float64) {
	// Port red (-X) and starboard green (+X) navigation lanterns on bridge/mast wings.
	mdstrAddBox(m.navRed, -wingX, wingY, wingZ, 0.28, 0.28, 0.28)
	mdstrAddBox(m.navGreen, wingX, wingY, wingZ, 0.28, 0.28, 0.28)
	// Masthead white steaming light & top red aircraft warning beacon.
	mdstrAddBox(m.floodlight, 0, mastTopY-0.55, mastZ+0.18, 0.26, 0.26, 0.26)
	mdstrAddBox(m.navRed, 0, mastTopY, mastZ, 0.24, 0.24, 0.24)
	// Aft hangar floodlights illuminating the helicopter flight deck.
	for _, side := range []float64{-1, 1} {
		mdstrAddBox(m.floodlight, side*floodX, floodY, floodZ, 0.36, 0.22, 0.22)
		// Flight deck perimeter corner markers.
		mdstrAddBox(m.floodlight, side*floodX*1.15, floodY*0.42, heliZ, 0.20, 0.14, 0.20)
	}
}

func mdstrAddRailingRun(railSub, postSub *mdstrSubmesh, p0, p1 math3d.Vec3, height float64, posts int) {
	if posts < 2 {
		posts = 2
	}
	for i := 0; i < posts; i++ {
		t := float64(i) / float64(posts-1)
		px := float64(p0.X) + (float64(p1.X)-float64(p0.X))*t
		py := float64(p0.Y) + (float64(p1.Y)-float64(p0.Y))*t
		pz := float64(p0.Z) + (float64(p1.Z)-float64(p0.Z))*t
		mdstrAddBox(postSub, px, py+height*0.5, pz, 0.05, height, 0.05)
	}
	top0 := math3d.Vec3{X: p0.X, Y: p0.Y + float32(height), Z: p0.Z}
	top1 := math3d.Vec3{X: p1.X, Y: p1.Y + float32(height), Z: p1.Z}
	mid0 := math3d.Vec3{X: p0.X, Y: p0.Y + float32(height*0.52), Z: p0.Z}
	mid1 := math3d.Vec3{X: p1.X, Y: p1.Y + float32(height*0.52), Z: p1.Z}
	mdstrAddStrut(railSub, top0, top1, 0.032)
	mdstrAddStrut(railSub, mid0, mid1, 0.024)
}

// --- Low-level geometry primitives ---

func mdstrAddTri(sub *mdstrSubmesh, a, b, c math3d.Vec3, ua, ub, uc math3d.Vec2) {
	abx, aby, abz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
	acx, acy, acz := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
	nx := aby*acz - abz*acy
	ny := abz*acx - abx*acz
	nz := abx*acy - aby*acx
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-8 || math.IsNaN(l) || math.IsInf(l, 0) {
		return
	}
	n := math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)}

	base := uint32(len(sub.positions))
	sub.positions = append(sub.positions, a, b, c)
	sub.normals = append(sub.normals, n, n, n)
	sub.uvs = append(sub.uvs, ua, ub, uc)
	sub.indices = append(sub.indices, base, base+1, base+2)
}

func mdstrAddQuad(sub *mdstrSubmesh, a, b, c, d math3d.Vec3, uScale, vScale float32) {
	ua := math3d.Vec2{X: 0, Y: 0}
	ub := math3d.Vec2{X: uScale, Y: 0}
	uc := math3d.Vec2{X: uScale, Y: vScale}
	ud := math3d.Vec2{X: 0, Y: vScale}
	mdstrAddTri(sub, a, b, c, ua, ub, uc)
	mdstrAddTri(sub, a, c, d, ua, uc, ud)
}

func mdstrAddBox(sub *mdstrSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mdstrAddBoxRot(sub, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mdstrAddBoxRot(sub *mdstrSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cxr, sxr := math.Cos(rx), math.Sin(rx)
	cyr, syr := math.Cos(ry), math.Sin(ry)
	czr, szr := math.Cos(rz), math.Sin(rz)

	pt := func(x, y, z float64) math3d.Vec3 {
		// Z -> X -> Y Euler rotation.
		x1 := x*czr - y*szr
		y1 := x*szr + y*czr
		z1 := z

		y2 := y1*cxr - z1*sxr
		z2 := y1*sxr + z1*cxr
		x2 := x1

		x3 := x2*cyr + z2*syr
		z3 := -x2*syr + z2*cyr
		y3 := y2

		return math3d.Vec3{X: float32(cx + x3), Y: float32(cy + y3), Z: float32(cz + z3)}
	}

	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	mdstrAddQuad(sub, p001, p101, p111, p011, float32(sx), float32(sy)) // +Z
	mdstrAddQuad(sub, p100, p000, p010, p110, float32(sx), float32(sy)) // -Z
	mdstrAddQuad(sub, p101, p100, p110, p111, float32(sz), float32(sy)) // +X
	mdstrAddQuad(sub, p000, p001, p011, p010, float32(sz), float32(sy)) // -X
	mdstrAddQuad(sub, p011, p111, p110, p010, float32(sx), float32(sz)) // +Y
	mdstrAddQuad(sub, p000, p100, p101, p001, float32(sx), float32(sz)) // -Y
}

// mdstrAddTaperedBox emits a frustum block with bottom at baseY and top at baseY+h.
func mdstrAddTaperedBox(sub *mdstrSubmesh, cx, baseY, cz, botW, botD, topW, topD, h float64) {
	if botW <= 1e-6 || botD <= 1e-6 || topW <= 1e-6 || topD <= 1e-6 || h <= 1e-6 {
		return
	}
	bw, bd := botW*0.5, botD*0.5
	tw, td := topW*0.5, topD*0.5
	y0, y1 := float32(baseY), float32(baseY+h)

	b00 := math3d.Vec3{X: float32(cx - bw), Y: y0, Z: float32(cz - bd)}
	b10 := math3d.Vec3{X: float32(cx + bw), Y: y0, Z: float32(cz - bd)}
	b11 := math3d.Vec3{X: float32(cx + bw), Y: y0, Z: float32(cz + bd)}
	b01 := math3d.Vec3{X: float32(cx - bw), Y: y0, Z: float32(cz + bd)}

	t00 := math3d.Vec3{X: float32(cx - tw), Y: y1, Z: float32(cz - td)}
	t10 := math3d.Vec3{X: float32(cx + tw), Y: y1, Z: float32(cz - td)}
	t11 := math3d.Vec3{X: float32(cx + tw), Y: y1, Z: float32(cz + td)}
	t01 := math3d.Vec3{X: float32(cx - tw), Y: y1, Z: float32(cz + td)}

	mdstrAddQuad(sub, b01, b11, t11, t01, float32(botW), float32(h)) // +Z
	mdstrAddQuad(sub, b10, b00, t00, t10, float32(botW), float32(h)) // -Z
	mdstrAddQuad(sub, b11, b10, t10, t11, float32(botD), float32(h)) // +X
	mdstrAddQuad(sub, b00, b01, t01, t00, float32(botD), float32(h)) // -X
	mdstrAddQuad(sub, t01, t11, t10, t00, float32(topW), float32(topD))
	mdstrAddQuad(sub, b00, b10, b11, b01, float32(botW), float32(botD))
}

func mdstrAddDome(sub *mdstrSubmesh, cx, baseY, cz, r float64, segs int) {
	if r <= 1e-6 || segs < 4 {
		return
	}
	rings := 4
	for ri := 0; ri < rings; ri++ {
		phi0 := float64(ri) * (math.Pi * 0.5) / float64(rings)
		phi1 := float64(ri+1) * (math.Pi * 0.5) / float64(rings)
		y0 := baseY + math.Sin(phi0)*r
		y1 := baseY + math.Sin(phi1)*r
		r0 := math.Cos(phi0) * r
		r1 := math.Cos(phi1) * r
		for si := 0; si < segs; si++ {
			a0 := float64(si) * 2.0 * math.Pi / float64(segs)
			a1 := float64(si+1) * 2.0 * math.Pi / float64(segs)
			p00 := math3d.Vec3{X: float32(cx + math.Cos(a0)*r0), Y: float32(y0), Z: float32(cz + math.Sin(a0)*r0)}
			p10 := math3d.Vec3{X: float32(cx + math.Cos(a1)*r0), Y: float32(y0), Z: float32(cz + math.Sin(a1)*r0)}
			p11 := math3d.Vec3{X: float32(cx + math.Cos(a1)*r1), Y: float32(y1), Z: float32(cz + math.Sin(a1)*r1)}
			p01 := math3d.Vec3{X: float32(cx + math.Cos(a0)*r1), Y: float32(y1), Z: float32(cz + math.Sin(a0)*r1)}
			if ri == rings-1 {
				apex := math3d.Vec3{X: float32(cx), Y: float32(baseY + r), Z: float32(cz)}
				mdstrAddTri(sub, p10, p00, apex, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
			} else {
				mdstrAddQuad(sub, p10, p00, p01, p11, 1, 1)
			}
		}
	}
}

func mdstrAddStrut(sub *mdstrSubmesh, p0, p1 math3d.Vec3, halfWidth float64) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-5 || halfWidth <= 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	var ux, uy, uz float64
	if math.Abs(ay) < 0.9 {
		ux, uy, uz = -az, 0, ax
	} else {
		ux, uy, uz = 1, 0, 0
	}
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	corner := func(base math3d.Vec3, su, sv float64) math3d.Vec3 {
		return math3d.Vec3{
			X: base.X + float32(halfWidth*(su*ux+sv*vx)),
			Y: base.Y + float32(halfWidth*(su*uy+sv*vy)),
			Z: base.Z + float32(halfWidth*(su*uz+sv*vz)),
		}
	}

	b0 := corner(p0, -1, -1)
	b1 := corner(p0, 1, -1)
	b2 := corner(p0, 1, 1)
	b3 := corner(p0, -1, 1)

	t0 := corner(p1, -1, -1)
	t1 := corner(p1, 1, -1)
	t2 := corner(p1, 1, 1)
	t3 := corner(p1, -1, 1)

	uvLen := float32(length)
	uvW := float32(halfWidth * 2)
	mdstrAddQuad(sub, b0, b1, t1, t0, uvW, uvLen)
	mdstrAddQuad(sub, b1, b2, t2, t1, uvW, uvLen)
	mdstrAddQuad(sub, b2, b3, t3, t2, uvW, uvLen)
	mdstrAddQuad(sub, b3, b0, t0, t3, uvW, uvLen)
	mdstrAddQuad(sub, b3, b2, b1, b0, uvW, uvW)
	mdstrAddQuad(sub, t0, t1, t2, t3, uvW, uvW)
}

func mdstrAddCylinder(sub *mdstrSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	var ux, uy, uz float64
	if math.Abs(ay) < 0.9 {
		ux, uy, uz = -az, 0, ax
	} else {
		ux, uy, uz = 1, 0, 0
	}
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	ringPt := func(base math3d.Vec3, r, ang float64) math3d.Vec3 {
		c, s := math.Cos(ang), math.Sin(ang)
		return math3d.Vec3{
			X: base.X + float32(r*(c*ux+s*vx)),
			Y: base.Y + float32(r*(c*uy+s*vy)),
			Z: base.Z + float32(r*(c*uz+s*vz)),
		}
	}

	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		b0 := ringPt(p0, r0, a0)
		b1 := ringPt(p0, r0, a1)
		t0 := ringPt(p1, r1, a0)
		t1 := ringPt(p1, r1, a1)

		mdstrAddQuad(sub, b1, b0, t0, t1, 1, 1)
		if r0 > 1e-5 {
			mdstrAddTri(sub, b0, b1, p0, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 0.5})
		}
		if r1 > 1e-5 {
			mdstrAddTri(sub, t1, t0, p1, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 0.5})
		}
	}
}
