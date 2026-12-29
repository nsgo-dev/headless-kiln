package meshga

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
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
	mgalnStylePirate   = "pirate"
	mgalnStyleRoyal    = "royal"
	mgalnStyleTreasure = "treasure"

	mgalnDefaultStyle = mgalnStylePirate
	mgalnDefaultSail  = 0.8
	mgalnDefaultSeed  = int64(1)

	mgalnMinDim = 1.0
	mgalnMaxDim = 250.0
)

var MeshgalleonCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshgalleon",
	Summary: "Generate procedural Age-of-Sail tall ship galleon GLBs (pirate, royal, treasure), and pirate ships: a weathered pirate galleon, a two-masted brigantine and a haunted ghost ship",
	Define:  mgalnDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"pirate-galleon", "galleon"}, {"brigantine", "brigantine"}, {"ghost", "ghost"}},
	Command: mprshCommand,
})

type mgalnOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Sail   float64
	Lit    bool
	Seed   int64
}

type mgalnReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Sail      float64    `json:"sail"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgalnResult struct {
	clikit.Result
	mgalnReport
}

func mgalnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		sail    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgalnDefaultStyle, "galleon `style`: pirate, royal, or treasure; kiln gen mesh ship makes a simple low-poly galleon")
	fs.Float64Var(&width, "width", 0, "overall ship beam and yardarm width in `metres` (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "overall ship length in `metres` (0 = style default)")
	fs.Float64Var(&height, "height", 0, "overall ship mast height in `metres` (0 = style default)")
	fs.Float64Var(&sail, "sail", mgalnDefaultSail, "sail billow and deploy `factor` in [0.0, 1.0]")
	fs.BoolVar(&lit, "lit", true, "include emissive stern cabin gallery windows and ornate stern lanterns")
	fs.Int64Var(&seed, "seed", mgalnDefaultSeed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh galleon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh galleon needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mgalnValidStyle(styleNorm) {
			return clikit.Usagef("-style must be pirate, royal, or treasure, got %q", style)
		}
		if err := mgalnValidateDim("-width", width); err != nil {
			return err
		}
		if err := mgalnValidateDim("-depth", depth); err != nil {
			return err
		}
		if err := mgalnValidateDim("-height", height); err != nil {
			return err
		}
		if !mgalnIsFinite(sail) || sail < 0.0 || sail > 1.0 {
			return clikit.Usagef("-sail must be finite and in [0.0, 1.0], got %v", sail)
		}

		opts := mgalnOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Sail:   sail,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mgalnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgalnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgalleon"},
			mgalnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, w=%.3gm, d=%.3gm, h=%.3gm, sail=%.2f, lit=%t, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Sail, rep.Lit, len(rep.Materials), rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgalnValidStyle(s string) bool {
	switch s {
	case mgalnStylePirate, mgalnStyleRoyal, mgalnStyleTreasure:
		return true
	default:
		return false
	}
}

func mgalnValidateDim(flagName string, v float64) error {
	if !mgalnIsFinite(v) {
		return clikit.Usagef("%s must be finite, got %v", flagName, v)
	}
	if v == 0 {
		return nil
	}
	if v < mgalnMinDim || v > mgalnMaxDim {
		return clikit.Usagef("%s must be 0 or in [%.1f, %.1f], got %v", flagName, mgalnMinDim, mgalnMaxDim, v)
	}
	return nil
}

func mgalnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// ---------------------------------------------------------------------------
// Deterministic RNG (SplitMix64)
// ---------------------------------------------------------------------------

type mgalnRNG struct {
	state uint64
}

func mgalnNewRNG(seed int64) *mgalnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mgalnRNG{state: s}
}

func (r *mgalnRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgalnRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mgalnRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// ---------------------------------------------------------------------------
// Submeshes & PBR Material Palette
// ---------------------------------------------------------------------------

type mgalnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgalnBuffers struct {
	hull    mgalnSubmesh // curved oak hull planking, keel, rudder, bulwarks
	deck    mgalnSubmesh // weathered/teak deck planking, hatches, helm wheel, capstan
	trim    mgalnSubmesh // gun-stripe wales, stern gallery frames, railings, flags
	spars   mgalnSubmesh // stepped masts, yardarms, bowsprit, fighting tops, lateen yard
	sail    mgalnSubmesh // billowing square sails, spritsail, jib & mizzen lateen sail
	rigging mgalnSubmesh // standing shrouds, ratlines, forestays, backstays, gammoning
	metal   mgalnSubmesh // broadside cannon barrels, anchors, mast hoops, lantern cages
	gold    mgalnSubmesh // gilded sterncastle trim, figurehead, lantern crowns, crests
	glow    mgalnSubmesh // emissive stern gallery windows & stern lantern cores (-lit)
}

func (b *mgalnBuffers) all() []*mgalnSubmesh {
	return []*mgalnSubmesh{
		&b.hull,
		&b.deck,
		&b.trim,
		&b.spars,
		&b.sail,
		&b.rigging,
		&b.metal,
		&b.gold,
		&b.glow,
	}
}

func mgalnSRGBToLinear(r, g, b float64) [3]float32 {
	conv := func(c float64) float32 {
		if c <= 0.04045 {
			return float32(c / 12.92)
		}
		return float32(math.Pow((c+0.055)/1.055, 2.4))
	}
	return [3]float32{conv(r), conv(g), conv(b)}
}

func mgalnHexLinear(hex string) [3]float32 {
	h := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(h) != 6 {
		return [3]float32{0.5, 0.5, 0.5}
	}
	var rv, gv, bv uint64
	fmt.Sscanf(h, "%02x%02x%02x", &rv, &gv, &bv)
	return mgalnSRGBToLinear(float64(rv)/255.0, float64(gv)/255.0, float64(bv)/255.0)
}

// mgalnTwoSided are the materials of sails and of trim that is open at its ends.
var mgalnTwoSided = []string{
	"galleon_pirate_charcoal_sail", "galleon_pirate_crimson_trim", "galleon_royal_cream_sail", "galleon_royal_ochre_stripe", "galleon_treasure_crimson_lacquer", "galleon_treasure_ivory_sail",
}

func mgalnMaterialsForStyle(style string) [9]scenemodel.Material {
	makeMat := func(name, hex string, rough, metal float32) scenemodel.Material {
		c := mgalnHexLinear(hex)
		return scenemodel.Material{
			Name:        name,
			DoubleSided: slices.Contains(mgalnTwoSided, name),
			BaseColor:   math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 1},
			Roughness:   rough,
			Metallic:    metal,
		}
	}
	makeEmissive := func(name, hex string, gain float32) scenemodel.Material {
		c := mgalnHexLinear(hex)
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 1},
			Emissive:  math3d.Vec3{X: c[0] * gain, Y: c[1] * gain, Z: c[2] * gain},
			Roughness: 0.16,
			Metallic:  0.06,
		}
	}

	var hull, deck, trim, spars, sail, rigging, metal, gold, glow scenemodel.Material
	switch style {
	case mgalnStyleRoyal:
		hull = makeMat("galleon_royal_navy_hull", "#1f2e42", 0.72, 0.06)
		deck = makeMat("galleon_royal_teak_deck", "#a68459", 0.78, 0.03)
		trim = makeMat("galleon_royal_ochre_stripe", "#d8a538", 0.56, 0.08)
		spars = makeMat("galleon_royal_spruce_spars", "#8a6640", 0.68, 0.04)
		sail = makeMat("galleon_royal_cream_sail", "#ece4d2", 0.88, 0.01)
		rigging = makeMat("galleon_royal_tarred_rigging", "#3b332a", 0.92, 0.02)
		metal = makeMat("galleon_royal_brass_cannons", "#bd9642", 0.30, 0.90)
		gold = makeMat("galleon_royal_gilt_crest", "#deb33e", 0.24, 0.92)
		glow = makeEmissive("galleon_royal_lantern_glow", "#ffc258", 2.7)
	case mgalnStyleTreasure:
		hull = makeMat("galleon_treasure_mahogany_hull", "#4a2318", 0.66, 0.05)
		deck = makeMat("galleon_treasure_cedar_deck", "#9d6f45", 0.68, 0.04)
		trim = makeMat("galleon_treasure_crimson_lacquer", "#8f1d24", 0.44, 0.12)
		spars = makeMat("galleon_treasure_chestnut_spars", "#6d4629", 0.60, 0.05)
		sail = makeMat("galleon_treasure_ivory_sail", "#f3e7ca", 0.82, 0.02)
		rigging = makeMat("galleon_treasure_braided_rigging", "#4a3b2c", 0.90, 0.02)
		metal = makeMat("galleon_treasure_bronze_cannons", "#cc9c3c", 0.26, 0.92)
		gold = makeMat("galleon_treasure_gilded_gold", "#f2c638", 0.18, 0.96)
		glow = makeEmissive("galleon_treasure_cabin_glow", "#ffd24c", 3.2)
	default: // pirate
		hull = makeMat("galleon_pirate_tarred_oak", "#2e241d", 0.86, 0.04)
		deck = makeMat("galleon_pirate_weathered_deck", "#78644d", 0.88, 0.02)
		trim = makeMat("galleon_pirate_crimson_trim", "#5c221e", 0.78, 0.10)
		spars = makeMat("galleon_pirate_dark_spars", "#4c3928", 0.82, 0.03)
		sail = makeMat("galleon_pirate_charcoal_sail", "#27272c", 0.92, 0.01)
		rigging = makeMat("galleon_pirate_hemp_rigging", "#332a22", 0.94, 0.02)
		metal = makeMat("galleon_pirate_cast_iron", "#383c40", 0.52, 0.86)
		gold = makeMat("galleon_pirate_bone_brass", "#c7b897", 0.56, 0.35)
		glow = makeEmissive("galleon_pirate_amber_glow", "#ff9226", 2.9)
	}

	return [9]scenemodel.Material{hull, deck, trim, spars, sail, rigging, metal, gold, glow}
}

// ---------------------------------------------------------------------------
// Build Pipeline & GLB Export
// ---------------------------------------------------------------------------

func mgalnBuild(opts mgalnOptions) (*scenemodel.Built, mgalnReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mgalnDefaultStyle
	}
	if !mgalnValidStyle(style) {
		return nil, mgalnReport{}, fmt.Errorf("gen mesh galleon: unsupported style %q", opts.Style)
	}
	if err := mgalnValidateDim("width", opts.Width); err != nil {
		return nil, mgalnReport{}, err
	}
	if err := mgalnValidateDim("depth", opts.Depth); err != nil {
		return nil, mgalnReport{}, err
	}
	if err := mgalnValidateDim("height", opts.Height); err != nil {
		return nil, mgalnReport{}, err
	}
	if !mgalnIsFinite(opts.Sail) || opts.Sail < 0.0 || opts.Sail > 1.0 {
		return nil, mgalnReport{}, fmt.Errorf("gen mesh galleon: sail must be finite and in [0.0, 1.0], got %v", opts.Sail)
	}

	var bufs mgalnBuffers
	rng := mgalnNewRNG(opts.Seed)
	mgalnAssembleGalleon(&bufs, style, opts.Sail, opts.Lit, rng)

	if !opts.Lit {
		bufs.glow = mgalnSubmesh{}
	}

	// Ground cleanly at y = 0 before applying optional dimension overrides.
	allSubs := bufs.all()
	bMin, bMax := mgalnComputeBounds(allSubs)
	if mgalnIsFinite(bMin[1]) {
		minY := bMin[1]
		for _, s := range allSubs {
			for i, v := range s.positions {
				s.positions[i] = math3d.Vec3{
					X: v.X,
					Y: float32(float64(v.Y) - minY),
					Z: v.Z,
				}
			}
		}
		bMin, bMax = mgalnComputeBounds(allSubs)
	}

	natW := bMax[0] - bMin[0]
	natH := bMax[1] - bMin[1]
	natD := bMax[2] - bMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && natW > 1e-6 {
		sx = opts.Width / natW
	}
	if opts.Height > 0 && natH > 1e-6 {
		sy = opts.Height / natH
	}
	if opts.Depth > 0 && natD > 1e-6 {
		sz = opts.Depth / natD
	}
	if sx != 1.0 || sy != 1.0 || sz != 1.0 {
		mgalnScaleSubs(allSubs, sx, sy, sz)
		bMin, bMax = mgalnComputeBounds(allSubs)
	}

	mats := mgalnMaterialsForStyle(style)
	parts := make([]scenemodel.Part, 0, len(allSubs))
	matNames := make([]string, 0, len(allSubs))
	totalVerts := 0
	totalTris := 0

	for i, sub := range allSubs {
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[i],
		})
		matNames = append(matNames, mats[i].Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("galleon")
	if err := root.AddChild(node); err != nil {
		return nil, mgalnReport{}, fmt.Errorf("gen mesh galleon: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"galleon": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "galleon",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mgalnReport{
		Style:     style,
		Width:     mgalnCleanFloat(bMax[0] - bMin[0]),
		Depth:     mgalnCleanFloat(bMax[2] - bMin[2]),
		Height:    mgalnCleanFloat(bMax[1] - bMin[1]),
		Sail:      mgalnCleanFloat(opts.Sail),
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgalnCleanVec3(bMin),
		BoundsMax: mgalnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgalnWriteGLB(outPath string, opts mgalnOptions) (mgalnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgalnReport{}, errors.New("gen mesh galleon: output path is required")
	}
	built, rep, err := mgalnBuild(opts)
	if err != nil {
		return mgalnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgalnReport{}, fmt.Errorf("gen mesh galleon: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgalnReport{}, fmt.Errorf("gen mesh galleon: mkdir: %w", err)
	}
	if err := mgalnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgalnReport{}, fmt.Errorf("gen mesh galleon: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mgalnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgalleon-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

func mgalnComputeBounds(subs []*mgalnSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, s := range subs {
		for _, v := range s.positions {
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
	return bMin, bMax
}

func mgalnScaleSubs(subs []*mgalnSubmesh, sx, sy, sz float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, s := range subs {
		for i, v := range s.positions {
			s.positions[i] = math3d.Vec3{
				X: float32(float64(v.X) * sx),
				Y: float32(float64(v.Y) * sy),
				Z: float32(float64(v.Z) * sz),
			}
		}
		for i, n := range s.normals {
			nx := float64(n.X) * invX
			ny := float64(n.Y) * invY
			nz := float64(n.Z) * invZ
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l > 1e-9 {
				s.normals[i] = math3d.Vec3{
					X: float32(nx / l),
					Y: float32(ny / l),
					Z: float32(nz / l),
				}
			}
		}
	}
}

func mgalnCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e5) / 1e5
}

func mgalnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgalnCleanFloat(v[0]), mgalnCleanFloat(v[1]), mgalnCleanFloat(v[2])}
}

// ---------------------------------------------------------------------------
// Math & Geometry Primitives
// ---------------------------------------------------------------------------

type mgalnVec3 struct{ X, Y, Z float64 }

func mgalnV3(x, y, z float64) mgalnVec3 { return mgalnVec3{X: x, Y: y, Z: z} }

func (v mgalnVec3) add(o mgalnVec3) mgalnVec3 { return mgalnVec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z} }
func (v mgalnVec3) sub(o mgalnVec3) mgalnVec3 { return mgalnVec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z} }
func (v mgalnVec3) scale(s float64) mgalnVec3 {
	return mgalnVec3{v.X * s, v.Y * s, v.Z * s}
}
func (v mgalnVec3) dot(o mgalnVec3) float64 { return v.X*o.X + v.Y*o.Y + v.Z*o.Z }
func (v mgalnVec3) cross(o mgalnVec3) mgalnVec3 {
	return mgalnVec3{
		v.Y*o.Z - v.Z*o.Y,
		v.Z*o.X - v.X*o.Z,
		v.X*o.Y - v.Y*o.X,
	}
}
func (v mgalnVec3) len() float64 { return math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z) }
func (v mgalnVec3) norm() mgalnVec3 {
	l := v.len()
	if l < 1e-12 {
		return mgalnVec3{0, 1, 0}
	}
	return mgalnVec3{v.X / l, v.Y / l, v.Z / l}
}
func (v mgalnVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.X), Y: float32(v.Y), Z: float32(v.Z)}
}

func mgalnRotY(v mgalnVec3, ang float64) mgalnVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mgalnVec3{X: v.X*c - v.Z*s, Y: v.Y, Z: v.X*s + v.Z*c}
}

func mgalnRotX(v mgalnVec3, ang float64) mgalnVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mgalnVec3{X: v.X, Y: v.Y*c - v.Z*s, Z: v.Y*s + v.Z*c}
}

func mgalnLerp(a, b, t float64) float64 { return a + (b-a)*t }

func mgalnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (s *mgalnSubmesh) addVert(p, n mgalnVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, p.to32())
	s.normals = append(s.normals, nn.to32())
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mgalnSubmesh) addQuad(a, b, c, d mgalnVec3, n mgalnVec3) {
	i0 := s.addVert(a, n, 0, 0)
	i1 := s.addVert(b, n, 1, 0)
	i2 := s.addVert(c, n, 1, 1)
	i3 := s.addVert(d, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mgalnSubmesh) addQuadAuto(a, b, c, d mgalnVec3, u0, v0, u1, v1 float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() < 1e-10 {
		n = c.sub(a).cross(d.sub(a))
	}
	nn := n.norm()
	i0 := s.addVert(a, nn, u0, v0)
	i1 := s.addVert(b, nn, u1, v0)
	i2 := s.addVert(c, nn, u1, v1)
	i3 := s.addVert(d, nn, u0, v1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mgalnSubmesh) addTriAuto(a, b, c mgalnVec3) {
	n := b.sub(a).cross(c.sub(a)).norm()
	i0 := s.addVert(a, n, 0, 0)
	i1 := s.addVert(b, n, 1, 0)
	i2 := s.addVert(c, n, 0.5, 1)
	s.indices = append(s.indices, i0, i1, i2)
}

func mgalnAddBox(s *mgalnSubmesh, center mgalnVec3, hx, hy, hz, yaw float64) {
	mgalnAddBoxTilted(s, center, hx, hy, hz, 0, yaw)
}

func mgalnAddBoxTilted(s *mgalnSubmesh, center mgalnVec3, hx, hy, hz, pitchRad, yawRad float64) {
	xform := func(v mgalnVec3) mgalnVec3 {
		return mgalnRotY(mgalnRotX(v, pitchRad), yawRad).add(center)
	}
	xformN := func(v mgalnVec3) mgalnVec3 {
		return mgalnRotY(mgalnRotX(v, pitchRad), yawRad).norm()
	}

	p := [8]mgalnVec3{
		xform(mgalnV3(-hx, -hy, -hz)), // 0
		xform(mgalnV3(+hx, -hy, -hz)), // 1
		xform(mgalnV3(+hx, +hy, -hz)), // 2
		xform(mgalnV3(-hx, +hy, -hz)), // 3
		xform(mgalnV3(-hx, -hy, +hz)), // 4
		xform(mgalnV3(+hx, -hy, +hz)), // 5
		xform(mgalnV3(+hx, +hy, +hz)), // 6
		xform(mgalnV3(-hx, +hy, +hz)), // 7
	}

	s.addQuad(p[4], p[5], p[6], p[7], xformN(mgalnV3(0, 0, 1)))  // +Z
	s.addQuad(p[1], p[0], p[3], p[2], xformN(mgalnV3(0, 0, -1))) // -Z
	s.addQuad(p[5], p[1], p[2], p[6], xformN(mgalnV3(1, 0, 0)))  // +X
	s.addQuad(p[0], p[4], p[7], p[3], xformN(mgalnV3(-1, 0, 0))) // -X
	s.addQuad(p[7], p[6], p[2], p[3], xformN(mgalnV3(0, 1, 0)))  // +Y
	s.addQuad(p[0], p[1], p[5], p[4], xformN(mgalnV3(0, -1, 0))) // -Y
}

func mgalnAddCylinder(s *mgalnSubmesh, cx, cz, y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	dy := y1 - y0
	dr := r0 - r1
	sl := math.Sqrt(dy*dy + dr*dr)
	ny := 0.0
	nr := 1.0
	if sl > 1e-9 {
		ny = dr / sl
		nr = dy / sl
	}

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mgalnV3(ca*nr, ny, sa*nr).norm()
		s.addVert(mgalnV3(cx+ca*r0, y0, cz+sa*r0), n, u, 0)
		s.addVert(mgalnV3(cx+ca*r1, y1, cz+sa*r1), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		s.indices = append(s.indices, a, b, d, a, d, c)
	}

	if capBot && r0 > 1e-6 {
		nBot := mgalnV3(0, -1, 0)
		ctr := s.addVert(mgalnV3(cx, y0, cz), nBot, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mgalnV3(cx+ca*r0, y0, cz+sa*r0), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, ctr, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if capTop && r1 > 1e-6 {
		nTop := mgalnV3(0, 1, 0)
		ctr := s.addVert(mgalnV3(cx, y1, cz), nTop, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mgalnV3(cx+ca*r1, y1, cz+sa*r1), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, ctr, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

func mgalnAddTube(s *mgalnSubmesh, p0, p1 mgalnVec3, r0, r1 float64, segs int, capped bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-7 {
		return
	}
	if segs < 3 {
		segs = 3
	}
	dir := axis.scale(1.0 / length)
	ref := mgalnV3(0, 1, 0)
	if math.Abs(dir.dot(ref)) > 0.92 {
		ref = mgalnV3(1, 0, 0)
	}
	uAxis := ref.cross(dir).norm()
	vAxis := dir.cross(uAxis).norm()

	dr := r0 - r1
	sl := math.Sqrt(length*length + dr*dr)
	along := dr / sl
	radial := length / sl

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radVec := uAxis.scale(ca).add(vAxis.scale(sa))
		n := radVec.scale(radial).add(dir.scale(along)).norm()
		s.addVert(p0.add(radVec.scale(r0)), n, u, 0)
		s.addVert(p1.add(radVec.scale(r1)), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		s.indices = append(s.indices, a, c, d, a, d, b)
	}

	if capped && r0 > 1e-6 {
		nBot := dir.scale(-1)
		ctr := s.addVert(p0, nBot, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radVec := uAxis.scale(ca).add(vAxis.scale(sa))
			s.addVert(p0.add(radVec.scale(r0)), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, ctr, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if capped && r1 > 1e-6 {
		nTop := dir
		ctr := s.addVert(p1, nTop, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radVec := uAxis.scale(ca).add(vAxis.scale(sa))
			s.addVert(p1.add(radVec.scale(r1)), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, ctr, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func mgalnAddSphere(s *mgalnSubmesh, center mgalnVec3, radius float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	baseIdx := uint32(len(s.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for g := 0; g <= segs; g++ {
			u := float64(g) / float64(segs)
			theta := u * 2 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			n := mgalnV3(nx, ny, nz).norm()
			p := center.add(mgalnV3(nx*radius, ny*radius, nz*radius))
			s.addVert(p, n, u, v)
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for g := 0; g < segs; g++ {
			a := baseIdx + uint32(r)*stride + uint32(g)
			b := a + stride
			c := a + 1
			d := b + 1
			if r > 0 {
				s.indices = append(s.indices, a, c, b)
			}
			if r < rings-1 {
				s.indices = append(s.indices, c, d, b)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Galleon Parametric Hull Math
// ---------------------------------------------------------------------------

type mgalnHullSpec struct {
	zStern        float64
	zBow          float64
	maxHalfBeam   float64
	keelY         float64
	deckY         float64
	bulwarkTopY   float64
	quarterDeckY  float64
	poopDeckY     float64
	forecastleY   float64
	tumblehomeAmt float64
	sternTowerH   float64
}

func mgalnSpecForStyle(style string) mgalnHullSpec {
	switch style {
	case mgalnStyleRoyal:
		return mgalnHullSpec{
			zStern:        -13.6,
			zBow:          14.8,
			maxHalfBeam:   4.45,
			keelY:         0.0,
			deckY:         4.9,
			bulwarkTopY:   6.0,
			quarterDeckY:  6.4,
			poopDeckY:     8.1,
			forecastleY:   6.2,
			tumblehomeAmt: 0.24,
			sternTowerH:   2.3,
		}
	case mgalnStyleTreasure:
		return mgalnHullSpec{
			zStern:        -14.0,
			zBow:          14.4,
			maxHalfBeam:   4.65,
			keelY:         0.0,
			deckY:         5.0,
			bulwarkTopY:   6.2,
			quarterDeckY:  6.7,
			poopDeckY:     8.8,
			forecastleY:   6.5,
			tumblehomeAmt: 0.26,
			sternTowerH:   2.8,
		}
	default: // pirate
		return mgalnHullSpec{
			zStern:        -12.8,
			zBow:          14.2,
			maxHalfBeam:   4.15,
			keelY:         0.0,
			deckY:         4.6,
			bulwarkTopY:   5.7,
			quarterDeckY:  6.0,
			poopDeckY:     7.6,
			forecastleY:   5.9,
			tumblehomeAmt: 0.22,
			sternTowerH:   2.1,
		}
	}
}

// mgalnHullPlanBeam returns the maximum half-beam at longitudinal parameter t in [0, 1] (0=stern, 1=bow).
func (h mgalnHullSpec) planBeam(t float64) float64 {
	t = mgalnClamp(t, 0, 1)
	if t >= 0.995 {
		return 0.08
	}
	// Broadest around t = 0.48, graceful transom at t = 0 (~60% beam), sharp bow taper at t = 1.
	var factor float64
	if t < 0.48 {
		u := t / 0.48
		factor = 0.60 + 0.40*math.Sin(u*math.Pi*0.5)
	} else {
		u := (t - 0.48) / 0.52
		factor = math.Pow(math.Cos(u*math.Pi*0.5), 0.78)
	}
	return math.Max(0.08, h.maxHalfBeam*factor)
}

// mgalnHullSheerY returns the top rail Y at longitudinal parameter t in [0, 1].
func (h mgalnHullSpec) sheerY(t float64) float64 {
	t = mgalnClamp(t, 0, 1)
	// Gentle sheer dip amidships, rising sharply toward stern and modestly toward forecastle.
	amid := t - 0.52
	sheer := 0.95 * amid * amid
	sternRise := 0.0
	if t < 0.36 {
		u := (0.36 - t) / 0.36
		sternRise = h.sternTowerH * u * u * (3 - 2*u)
	}
	bowRise := 0.0
	if t > 0.72 {
		u := (t - 0.72) / 0.28
		bowRise = 1.05 * u * u * (3 - 2*u)
	}
	return h.bulwarkTopY + sheer + sternRise + bowRise
}

// mgalnHullKeelProfileY returns the keel bottom Y at parameter t in [0, 1].
func (h mgalnHullSpec) keelProfileY(t float64) float64 {
	t = mgalnClamp(t, 0, 1)
	// Flat keel amidships (grounded at y=0), rising gently at sternpost and curving up at the stempost.
	if t > 0.78 {
		u := (t - 0.78) / 0.22
		return 2.6 * u * u * u
	}
	if t < 0.06 {
		u := (0.06 - t) / 0.06
		return 0.45 * u * u
	}
	return 0.0
}

// mgalnHullPoint evaluates a point on the starboard (+X) hull skin at (t, v) in [0,1]x[0,1].
func (h mgalnHullSpec) skinPoint(t, v float64, side float64) mgalnVec3 {
	z := mgalnLerp(h.zStern, h.zBow, t)
	yBot := h.keelProfileY(t)
	yTop := h.sheerY(t)
	y := mgalnLerp(yBot, yTop, v)

	maxB := h.planBeam(t)
	// Cross-section with rounded bilge and Age-of-Sail tumblehome above v = 0.45.
	var section float64
	if v < 0.45 {
		u := v / 0.45
		section = 0.12 + 0.88*math.Sin(u*math.Pi*0.5)
	} else {
		u := (v - 0.45) / 0.55
		// Inward tumblehome curve, more pronounced aft on the towering sterncastle.
		th := h.tumblehomeAmt * (1.0 + 0.25*(1.0-t))
		section = 1.0 - th*(u*u)
	}
	// At the bow tip, narrow cleanly into the stempost.
	if t > 0.94 {
		u := (t - 0.94) / 0.06
		section *= mgalnLerp(1.0, 0.22, u)
	}
	x := side * maxB * section
	return mgalnV3(x, y, z)
}

func (h mgalnHullSpec) zToT(z float64) float64 {
	return mgalnClamp((z-h.zStern)/(h.zBow-h.zStern), 0, 1)
}

// ---------------------------------------------------------------------------
// Complete Galleon Assembly
// ---------------------------------------------------------------------------

func mgalnAssembleGalleon(bufs *mgalnBuffers, style string, sailFactor float64, lit bool, rng *mgalnRNG) {
	spec := mgalnSpecForStyle(style)

	// 1. Curved Oak Galleon Hull, Keel, Stempost, Rudder, Wales & Main Deck
	mgalnBuildHullAndDecks(bufs, spec, style)

	// 2. Raised Forecastle, Catheads, Anchors & Beakhead
	mgalnBuildForecastle(bufs, spec, style)

	// 3. Towering Tiered Sterncastle, Gallery Windows & Ornate Stern Lanterns
	mgalnBuildSterncastle(bufs, spec, style, lit)

	// 4. Projecting Bowsprit, Spritsail Spar, Jib & Bow Figurehead
	mgalnBuildBowspritAndFigurehead(bufs, spec, style, sailFactor, rng)

	// 5. Three Tall Stepped Masts (Fore, Main, Mizzen) with Fighting Tops, Yards, Sails, Shrouds & Flags
	mgalnBuildMastsAndRigging(bufs, spec, style, sailFactor, rng)

	// 6. Broadside Rows of Bronze/Iron Cannon Barrels & Open Gunports
	mgalnBuildBroadsideCannons(bufs, spec, style)

	// 7. Wooden Helm Wheel, Binnacle & Ship's Capstan
	mgalnBuildDeckFurniture(bufs, spec, style)
}

// ---------------------------------------------------------------------------
// 1. Hull, Keel, Rudder, Gun-Stripe Wales & Main Deck
// ---------------------------------------------------------------------------

func mgalnBuildHullAndDecks(bufs *mgalnBuffers, spec mgalnHullSpec, style string) {
	const tSegs = 28
	const vSegs = 12

	// Loft starboard (+1) and port (-1) outer hull skins.
	for _, side := range []float64{1.0, -1.0} {
		for ti := 0; ti < tSegs; ti++ {
			t0 := float64(ti) / float64(tSegs)
			t1 := float64(ti+1) / float64(tSegs)
			for vi := 0; vi < vSegs; vi++ {
				v0 := float64(vi) / float64(vSegs)
				v1 := float64(vi+1) / float64(vSegs)

				p00 := spec.skinPoint(t0, v0, side)
				p10 := spec.skinPoint(t1, v0, side)
				p11 := spec.skinPoint(t1, v1, side)
				p01 := spec.skinPoint(t0, v1, side)

				if side > 0 {
					// Starboard (+X): outward normal points +X.
					bufs.hull.addQuadAuto(p00, p01, p11, p10, t0*4, v0*2, t1*4, v1*2)
				} else {
					// Port (-X): outward normal points -X.
					bufs.hull.addQuadAuto(p00, p10, p11, p01, t0*4, v0*2, t1*4, v1*2)
				}
			}
		}

		// Inner bulwark lining along the waist so open deck has solid thickness.
		const innerSteps = 22
		for ti := 0; ti < innerSteps; ti++ {
			t0 := float64(ti) / float64(innerSteps)
			t1 := float64(ti+1) / float64(innerSteps)
			outerTop0 := spec.skinPoint(t0, 1.0, side)
			outerTop1 := spec.skinPoint(t1, 1.0, side)
			inThick := 0.34
			inTop0 := mgalnV3(outerTop0.X-side*inThick, outerTop0.Y, outerTop0.Z)
			inTop1 := mgalnV3(outerTop1.X-side*inThick, outerTop1.Y, outerTop1.Z)
			inBot0 := mgalnV3(outerTop0.X-side*inThick, spec.deckY-0.1, outerTop0.Z)
			inBot1 := mgalnV3(outerTop1.X-side*inThick, spec.deckY-0.1, outerTop1.Z)

			if side > 0 {
				bufs.hull.addQuadAuto(inTop0, inBot0, inBot1, inTop1, t0*3, 0, t1*3, 1)
				// Cap-rail along top of bulwark
				bufs.trim.addQuadAuto(outerTop0, inTop0, inTop1, outerTop1, t0*4, 0, t1*4, 1)
			} else {
				bufs.hull.addQuadAuto(inBot0, inTop0, inTop1, inBot1, t0*3, 0, t1*3, 1)
				bufs.trim.addQuadAuto(inTop0, outerTop0, outerTop1, inTop1, t0*4, 0, t1*4, 1)
			}
		}
	}

	// Bottom keel closure strip between port & starboard at v = 0.
	for ti := 0; ti < tSegs; ti++ {
		t0 := float64(ti) / float64(tSegs)
		t1 := float64(ti+1) / float64(tSegs)
		s0 := spec.skinPoint(t0, 0, 1)
		s1 := spec.skinPoint(t1, 0, 1)
		p0 := spec.skinPoint(t0, 0, -1)
		p1 := spec.skinPoint(t1, 0, -1)
		bufs.hull.addQuadAuto(p0, s0, s1, p1, t0*4, 0, t1*4, 1)
	}

	// Transom stern closure at t = 0 (back wall of hull, -Z facing).
	for vi := 0; vi < vSegs; vi++ {
		v0 := float64(vi) / float64(vSegs)
		v1 := float64(vi+1) / float64(vSegs)
		pL0 := spec.skinPoint(0, v0, -1)
		pR0 := spec.skinPoint(0, v0, 1)
		pR1 := spec.skinPoint(0, v1, 1)
		pL1 := spec.skinPoint(0, v1, -1)
		bufs.hull.addQuadAuto(pR0, pL0, pL1, pR1, 0, v0, 1, v1)
	}

	// Heavy timber keel beam (grounded cleanly at y = 0) + curved stempost cutwater.
	keelZ0 := spec.zStern + 0.4
	keelZ1 := spec.zBow - 4.2
	mgalnAddBox(&bufs.hull, mgalnV3(0, 0.28, (keelZ0+keelZ1)*0.5), 0.26, 0.28, (keelZ1-keelZ0)*0.5, 0)

	// Curved stempost / cutwater rising up to beakhead.
	stemPts := []mgalnVec3{
		mgalnV3(0, 0.28, keelZ1),
		mgalnV3(0, 1.35, spec.zBow-2.2),
		mgalnV3(0, 3.10, spec.zBow-0.6),
		mgalnV3(0, 5.10, spec.zBow+0.4),
		mgalnV3(0, 6.45, spec.zBow+1.6),
	}
	for i := 0; i < len(stemPts)-1; i++ {
		mgalnAddTube(&bufs.hull, stemPts[i], stemPts[i+1], 0.28, 0.22, 8, true)
	}

	// Sternpost & hinged oak rudder blade at the stern (-Z).
	mgalnAddBox(&bufs.hull, mgalnV3(0, 2.35, spec.zStern-0.12), 0.22, 2.25, 0.26, 0)
	mgalnAddBox(&bufs.hull, mgalnV3(0, 1.95, spec.zStern-0.78), 0.14, 1.85, 0.46, 0)
	// Iron/brass rudder pintle straps
	for _, ry := range []float64{0.8, 1.8, 2.8} {
		mgalnAddBox(&bufs.metal, mgalnV3(0, ry, spec.zStern-0.42), 0.19, 0.08, 0.44, 0)
	}

	// Exterior horizontal wales / gun-stripe bands along both hull sides.
	waleLevels := []struct {
		v   float64
		sub *mgalnSubmesh
		rad float64
	}{
		{0.52, &bufs.trim, 0.14},
		{0.72, &bufs.trim, 0.15},
		{0.92, &bufs.trim, 0.13},
	}
	if style == mgalnStyleTreasure {
		waleLevels[1].sub = &bufs.gold
		waleLevels[2].sub = &bufs.gold
	} else if style == mgalnStyleRoyal {
		waleLevels[2].sub = &bufs.gold
	}
	for _, w := range waleLevels {
		for _, side := range []float64{1.0, -1.0} {
			for ti := 0; ti < tSegs; ti++ {
				t0 := float64(ti) / float64(tSegs)
				t1 := float64(ti+1) / float64(tSegs)
				p0 := spec.skinPoint(t0, w.v, side).add(mgalnV3(side*0.08, 0, 0))
				p1 := spec.skinPoint(t1, w.v, side).add(mgalnV3(side*0.08, 0, 0))
				mgalnAddTube(w.sub, p0, p1, w.rad, w.rad, 6, false)
			}
		}
	}

	// Main weather deck floor following hull planform.
	mgalnAddDeckSurface(&bufs.deck, spec, 0.04, 0.92, spec.deckY, 0.30, 18)

	// Main deck grating hatches with raised timber coaming.
	for _, hz := range []float64{1.8, 4.4} {
		mgalnAddBox(&bufs.trim, mgalnV3(0, spec.deckY+0.14, hz), 1.35, 0.14, 1.05, 0)
		mgalnAddBox(&bufs.deck, mgalnV3(0, spec.deckY+0.26, hz), 1.18, 0.05, 0.88, 0)
		for gx := -0.9; gx <= 0.91; gx += 0.36 {
			mgalnAddBox(&bufs.hull, mgalnV3(gx, spec.deckY+0.30, hz), 0.05, 0.03, 0.86, 0)
		}
	}
}

func mgalnAddDeckSurface(s *mgalnSubmesh, spec mgalnHullSpec, tStart, tEnd, y, inset float64, segs int) {
	for i := 0; i < segs; i++ {
		t0 := mgalnLerp(tStart, tEnd, float64(i)/float64(segs))
		t1 := mgalnLerp(tStart, tEnd, float64(i+1)/float64(segs))
		z0 := mgalnLerp(spec.zStern, spec.zBow, t0)
		z1 := mgalnLerp(spec.zStern, spec.zBow, t1)
		w0 := math.Max(0.15, spec.planBeam(t0)*0.84-inset)
		w1 := math.Max(0.15, spec.planBeam(t1)*0.84-inset)
		a := mgalnV3(-w0, y, z0)
		b := mgalnV3(-w1, y, z1)
		c := mgalnV3(w1, y, z1)
		d := mgalnV3(w0, y, z0)
		s.addQuad(a, b, c, d, mgalnV3(0, 1, 0))
	}
}

// ---------------------------------------------------------------------------
// 2. Raised Forecastle, Catheads, Anchors & Beakhead
// ---------------------------------------------------------------------------

func mgalnBuildForecastle(bufs *mgalnBuffers, spec mgalnHullSpec, style string) {
	tStart := 0.74
	tEnd := 0.96
	zForeAft := mgalnLerp(spec.zStern, spec.zBow, tStart)
	zForeTip := mgalnLerp(spec.zStern, spec.zBow, tEnd)
	wAft := spec.planBeam(tStart) * 0.78

	// Forecastle raised deck plank surface.
	mgalnAddDeckSurface(&bufs.deck, spec, tStart, tEnd, spec.forecastleY, 0.24, 8)

	// Transverse forecastle bulkhead facing aft (-Z) with central doorway & flanking ladders.
	bulkH := spec.forecastleY - spec.deckY
	mgalnAddBox(&bufs.hull, mgalnV3(0, spec.deckY+bulkH*0.5, zForeAft), wAft, bulkH*0.5, 0.16, 0)
	// Central cabin archway / door into forecastle
	mgalnAddBox(&bufs.trim, mgalnV3(0, spec.deckY+bulkH*0.42, zForeAft-0.16), 0.58, bulkH*0.42, 0.06, 0)
	// Forecastle aft railing balustrade
	mgalnAddBox(&bufs.trim, mgalnV3(0, spec.forecastleY+0.68, zForeAft), wAft, 0.07, 0.08, 0)
	for rx := -wAft + 0.3; rx <= wAft-0.25; rx += 0.55 {
		mgalnAddCylinder(&bufs.trim, rx, zForeAft, spec.forecastleY, spec.forecastleY+0.68, 0.045, 0.045, 6, false, false)
	}

	// Ship's bell belfry on forecastle aft rail.
	mgalnAddCylinder(&bufs.spars, -0.42, zForeAft+0.25, spec.forecastleY, spec.forecastleY+1.35, 0.06, 0.055, 6, false, true)
	mgalnAddCylinder(&bufs.spars, 0.42, zForeAft+0.25, spec.forecastleY, spec.forecastleY+1.35, 0.06, 0.055, 6, false, true)
	mgalnAddBox(&bufs.trim, mgalnV3(0, spec.forecastleY+1.42, zForeAft+0.25), 0.56, 0.10, 0.24, 0)
	mgalnAddCylinder(&bufs.gold, 0, zForeAft+0.25, spec.forecastleY+0.92, spec.forecastleY+1.26, 0.20, 0.08, 10, true, true)

	// Catheads projecting outward from bow shoulders + hanging heavy anchors.
	catZ := zForeTip - 1.3
	catW := spec.planBeam(0.88) * 0.85
	for _, side := range []float64{1.0, -1.0} {
		p0 := mgalnV3(side*(catW-0.3), spec.forecastleY+0.15, catZ)
		p1 := mgalnV3(side*(catW+1.25), spec.forecastleY+0.35, catZ+0.65)
		mgalnAddTube(&bufs.hull, p0, p1, 0.18, 0.14, 6, true)

		// Anchor hanging from cathead tip
		anchTop := p1.add(mgalnV3(0, -0.35, 0))
		anchBot := anchTop.add(mgalnV3(0, -2.05, 0))
		mgalnAddTube(&bufs.rigging, p1, anchTop, 0.05, 0.05, 6, false)
		// Anchor shank
		mgalnAddTube(&bufs.metal, anchTop, anchBot, 0.09, 0.11, 8, true)
		// Wooden anchor stock perpendicular to flukes
		mgalnAddBox(&bufs.hull, anchTop.add(mgalnV3(0, -0.25, 0)), 0.12, 0.12, 0.88, 0)
		// Twin curved flukes
		flukeL := anchBot.add(mgalnV3(0, 0.65, -0.82))
		flukeR := anchBot.add(mgalnV3(0, 0.65, 0.82))
		mgalnAddTube(&bufs.metal, anchBot, flukeL, 0.10, 0.04, 6, true)
		mgalnAddTube(&bufs.metal, anchBot, flukeR, 0.10, 0.04, 6, true)
		// Anchor ring
		mgalnAddCylinder(&bufs.metal, anchTop.X, anchTop.Z, anchTop.Y-0.06, anchTop.Y+0.12, 0.18, 0.18, 8, true, true)
	}

	// Forward beakhead grating platform projecting ahead of stempost.
	beakZ0 := spec.zBow - 0.8
	beakZ1 := spec.zBow + 2.6
	mgalnAddBoxTilted(&bufs.deck, mgalnV3(0, spec.forecastleY+0.12, (beakZ0+beakZ1)*0.5), 0.72, 0.09, (beakZ1-beakZ0)*0.5, -0.14, 0)
	// Sweeping curved beakhead headrails
	railSub := &bufs.trim
	if style == mgalnStyleTreasure {
		railSub = &bufs.gold
	}
	for _, side := range []float64{1.0, -1.0} {
		mgalnAddTube(railSub, mgalnV3(side*1.35, spec.forecastleY+0.35, beakZ0-0.6), mgalnV3(side*0.48, spec.forecastleY+0.78, beakZ1), 0.09, 0.07, 6, true)
		mgalnAddTube(railSub, mgalnV3(side*1.10, spec.forecastleY-0.25, beakZ0-0.4), mgalnV3(side*0.35, spec.forecastleY+0.25, beakZ1+0.2), 0.08, 0.06, 6, true)
	}
}

// ---------------------------------------------------------------------------
// 3. Towering Tiered Sterncastle, Gallery Windows & Ornate Stern Lanterns
// ---------------------------------------------------------------------------

func mgalnBuildSterncastle(bufs *mgalnBuffers, spec mgalnHullSpec, style string, lit bool) {
	// Quarterdeck (t = 0.02 .. 0.36)
	tQEnd := 0.36
	zQFront := mgalnLerp(spec.zStern, spec.zBow, tQEnd)
	wQFront := spec.planBeam(tQEnd) * 0.78
	mgalnAddDeckSurface(&bufs.deck, spec, 0.02, tQEnd, spec.quarterDeckY, 0.28, 10)

	// Quarterdeck front bulkhead & railing
	qBulkH := spec.quarterDeckY - spec.deckY
	mgalnAddBox(&bufs.hull, mgalnV3(0, spec.deckY+qBulkH*0.5, zQFront), wQFront, qBulkH*0.5, 0.16, 0)
	mgalnAddBox(&bufs.trim, mgalnV3(0, spec.quarterDeckY+0.65, zQFront), wQFront, 0.07, 0.08, 0)
	for rx := -wQFront + 0.3; rx <= wQFront-0.25; rx += 0.62 {
		mgalnAddCylinder(&bufs.trim, rx, zQFront, spec.quarterDeckY, spec.quarterDeckY+0.65, 0.045, 0.045, 6, false, false)
	}
	// Twin quarterdeck companionway stairways from main deck to quarterdeck
	for _, side := range []float64{1.0, -1.0} {
		sx := side * (wQFront - 0.75)
		for step := 0; step < 5; step++ {
			f := float64(step) / 4.0
			sy := mgalnLerp(spec.deckY+0.15, spec.quarterDeckY-0.12, f)
			sz := mgalnLerp(zQFront+1.15, zQFront+0.18, f)
			mgalnAddBox(&bufs.deck, mgalnV3(sx, sy, sz), 0.42, 0.06, 0.16, 0)
		}
	}

	// Poop Deck (t = 0.0 .. 0.19) — towering sterncastle tier
	tPEnd := 0.19
	zPFront := mgalnLerp(spec.zStern, spec.zBow, tPEnd)
	wPFront := spec.planBeam(tPEnd) * 0.72
	mgalnAddDeckSurface(&bufs.deck, spec, 0.0, tPEnd, spec.poopDeckY, 0.24, 8)

	// Great Cabin front bulkhead facing forward (+Z)
	pBulkH := spec.poopDeckY - spec.quarterDeckY
	mgalnAddBox(&bufs.hull, mgalnV3(0, spec.quarterDeckY+pBulkH*0.5, zPFront), wPFront, pBulkH*0.5, 0.18, 0)
	// Captain's cabin double doors & side cabin windows on forward face
	mgalnAddBox(&bufs.trim, mgalnV3(0, spec.quarterDeckY+pBulkH*0.44, zPFront+0.18), 0.72, pBulkH*0.42, 0.05, 0)
	winSub := &bufs.hull
	if lit {
		winSub = &bufs.glow
	}
	for _, side := range []float64{1.0, -1.0} {
		mgalnAddBox(winSub, mgalnV3(side*1.45, spec.quarterDeckY+pBulkH*0.54, zPFront+0.19), 0.36, 0.38, 0.04, 0)
		mgalnAddBox(&bufs.gold, mgalnV3(side*1.45, spec.quarterDeckY+pBulkH*0.54, zPFront+0.17), 0.44, 0.46, 0.03, 0)
	}

	// Poop deck side balustrades & forward rail
	railMat := &bufs.trim
	if style == mgalnStyleTreasure {
		railMat = &bufs.gold
	}
	mgalnAddBox(railMat, mgalnV3(0, spec.poopDeckY+0.68, zPFront), wPFront, 0.07, 0.08, 0)
	for rx := -wPFront + 0.3; rx <= wPFront-0.25; rx += 0.56 {
		mgalnAddCylinder(railMat, rx, zPFront, spec.poopDeckY, spec.poopDeckY+0.68, 0.04, 0.04, 6, false, false)
	}

	// Ornate Stern Transom Facade & Tiered Stern Cabin Gallery Windows (facing -Z)
	transomTopY := spec.poopDeckY + 1.15
	transomW := spec.planBeam(0.0) * 0.76
	// Curved gilded/carved taffrail crown arch across the stern top
	const archSegs = 10
	for i := 0; i < archSegs; i++ {
		u0 := float64(i)/float64(archSegs)*2 - 1
		u1 := float64(i+1)/float64(archSegs)*2 - 1
		x0, x1 := u0*transomW, u1*transomW
		y0 := transomTopY + 0.65*(1-u0*u0)
		y1 := transomTopY + 0.65*(1-u1*u1)
		mgalnAddTube(&bufs.gold, mgalnV3(x0, y0, spec.zStern-0.14), mgalnV3(x1, y1, spec.zStern-0.14), 0.16, 0.16, 6, true)
		// Fill backing under taffrail arch
		p0 := mgalnV3(x0, spec.poopDeckY-0.1, spec.zStern-0.06)
		p1 := mgalnV3(x1, spec.poopDeckY-0.1, spec.zStern-0.06)
		p2 := mgalnV3(x1, y1-0.05, spec.zStern-0.06)
		p3 := mgalnV3(x0, y0-0.05, spec.zStern-0.06)
		bufs.trim.addQuadAuto(p1, p0, p3, p2, 0, 0, 1, 1)
	}

	// Two horizontal stern gallery balconies + vertical gilded pilasters + glowing gallery windows
	tiers := []struct {
		yCenter float64
		winH    float64
		halfW   float64
		cols    int
	}{
		{spec.quarterDeckY + 0.85, 0.92, transomW * 0.92, 5},
		{spec.poopDeckY - 0.15, 0.84, transomW * 0.84, 5},
	}
	for _, tier := range tiers {
		// Projecting gallery sill balcony
		mgalnAddBox(&bufs.gold, mgalnV3(0, tier.yCenter-tier.winH*0.58, spec.zStern-0.28), tier.halfW+0.26, 0.11, 0.28, 0)
		mgalnAddBox(&bufs.trim, mgalnV3(0, tier.yCenter+tier.winH*0.56, spec.zStern-0.22), tier.halfW+0.22, 0.10, 0.20, 0)

		paneStep := (tier.halfW * 2) / float64(tier.cols)
		for c := 0; c < tier.cols; c++ {
			wx := -tier.halfW + (float64(c)+0.5)*paneStep
			// Window pane (glowing when -lit=true)
			mgalnAddBox(winSub, mgalnV3(wx, tier.yCenter, spec.zStern-0.16), paneStep*0.36, tier.winH*0.44, 0.05, 0)
			// Mullion crossbars
			mgalnAddBox(&bufs.gold, mgalnV3(wx, tier.yCenter, spec.zStern-0.21), paneStep*0.38, 0.035, 0.03, 0)
		}
		// Vertical carved pilasters between panes
		for c := 0; c <= tier.cols; c++ {
			px := -tier.halfW + float64(c)*paneStep
			mgalnAddBox(&bufs.gold, mgalnV3(px, tier.yCenter, spec.zStern-0.20), 0.085, tier.winH*0.54, 0.10, 0)
		}
	}

	// Side overhanging quarter-gallery windows on port & starboard of the sterncastle
	for _, side := range []float64{1.0, -1.0} {
		for qi := 0; qi < 3; qi++ {
			qz := spec.zStern + 0.9 + float64(qi)*1.15
			qt := spec.zToT(qz)
			qx := spec.skinPoint(qt, 0.86, side).X + side*0.18
			qy := spec.quarterDeckY + 0.92
			mgalnAddBox(&bufs.gold, mgalnV3(qx, qy, qz), 0.16, 0.56, 0.44, 0)
			mgalnAddBox(winSub, mgalnV3(qx+side*0.10, qy, qz), 0.08, 0.42, 0.32, 0)
		}
	}

	// Ornate Stern Lanterns perched atop the taffrail
	var lanterns []struct {
		x     float64
		y     float64
		scale float64
	}
	switch style {
	case mgalnStylePirate:
		lanterns = []struct {
			x     float64
			y     float64
			scale float64
		}{
			{0, transomTopY + 0.65, 1.05},
		}
	case mgalnStyleRoyal:
		lanterns = []struct {
			x     float64
			y     float64
			scale float64
		}{
			{0, transomTopY + 0.72, 1.15},
			{-1.45, transomTopY + 0.42, 0.85},
			{1.45, transomTopY + 0.42, 0.85},
		}
	default: // treasure — three grand glowing flagship stern lanterns
		lanterns = []struct {
			x     float64
			y     float64
			scale float64
		}{
			{0, transomTopY + 0.80, 1.35},
			{-1.65, transomTopY + 0.48, 1.02},
			{1.65, transomTopY + 0.48, 1.02},
		}
	}
	for _, ln := range lanterns {
		mgalnAddSternLantern(bufs, mgalnV3(ln.x, ln.y, spec.zStern-0.36), ln.scale, style, lit)
	}

	// Stern ensign flagstaff angled aft from the poop deck taffrail
	staffBase := mgalnV3(0, transomTopY+0.35, spec.zStern+0.12)
	staffTip := mgalnV3(0, transomTopY+3.8, spec.zStern-2.2)
	mgalnAddTube(&bufs.spars, staffBase, staffTip, 0.075, 0.045, 8, true)
	ensignSub := &bufs.trim
	if style == mgalnStylePirate {
		ensignSub = &bufs.sail
	}
	mgalnAddWavingFlag(ensignSub, staffTip.add(mgalnV3(0, -0.35, 0.15)), mgalnV3(0, 0, -1), 2.4, 1.35, style == mgalnStylePirate)
}

func mgalnAddSternLantern(bufs *mgalnBuffers, base mgalnVec3, sc float64, style string, lit bool) {
	frameSub := &bufs.gold
	if style == mgalnStylePirate {
		frameSub = &bufs.metal
	}
	// Curved support bracket
	mgalnAddTube(frameSub, base.add(mgalnV3(0, -0.45*sc, 0.30*sc)), base, 0.055*sc, 0.05*sc, 6, true)
	// Base pedestal cup
	mgalnAddCylinder(frameSub, base.X, base.Z, base.Y, base.Y+0.20*sc, 0.12*sc, 0.24*sc, 6, true, true)
	// Glowing hexagonal lantern glass core
	coreSub := &bufs.hull
	if lit {
		coreSub = &bufs.glow
	}
	mgalnAddCylinder(coreSub, base.X, base.Z, base.Y+0.20*sc, base.Y+0.88*sc, 0.21*sc, 0.27*sc, 6, true, true)
	// 6 vertical cage ribs
	for k := 0; k < 6; k++ {
		ang := float64(k) * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mgalnV3(base.X+ca*0.23*sc, base.Y+0.20*sc, base.Z+sa*0.23*sc)
		p1 := mgalnV3(base.X+ca*0.29*sc, base.Y+0.88*sc, base.Z+sa*0.29*sc)
		mgalnAddTube(frameSub, p0, p1, 0.025*sc, 0.025*sc, 5, false)
	}
	// Domed cap & finial spire
	mgalnAddCylinder(frameSub, base.X, base.Z, base.Y+0.88*sc, base.Y+1.16*sc, 0.31*sc, 0.09*sc, 6, true, true)
	mgalnAddSphere(frameSub, mgalnV3(base.X, base.Y+1.24*sc, base.Z), 0.085*sc, 6, 8)
}

// ---------------------------------------------------------------------------
// 4. Bowsprit, Spritsail Spar, Jib & Bow Figurehead
// ---------------------------------------------------------------------------

func mgalnBuildBowspritAndFigurehead(bufs *mgalnBuffers, spec mgalnHullSpec, style string, sailFactor float64, rng *mgalnRNG) {
	// Heavy bowsprit spar projecting forward & upward from forecastle stem.
	bsBase := mgalnV3(0, spec.forecastleY-0.15, spec.zBow-3.4)
	bsMid := mgalnV3(0, spec.forecastleY+2.75, spec.zBow+4.2)
	bsTip := mgalnV3(0, spec.forecastleY+4.55, spec.zBow+9.0)
	mgalnAddTube(&bufs.spars, bsBase, bsMid, 0.32, 0.20, 10, true)
	mgalnAddTube(&bufs.spars, bsMid, bsTip, 0.17, 0.09, 8, true)

	// Gammoning rope wraps lashing bowsprit to cutwater
	for i := 0; i < 4; i++ {
		f := 0.36 + float64(i)*0.05
		pTop := bsBase.add(bsMid.sub(bsBase).scale(f))
		pBot := mgalnV3(0, spec.forecastleY-1.1, pTop.Z-0.35)
		mgalnAddTube(&bufs.rigging, pTop, pBot, 0.055, 0.055, 6, false)
	}
	// Bowsprit cap & vertical jackstaff at tip
	mgalnAddCylinder(&bufs.metal, bsMid.X, bsMid.Z, bsMid.Y-0.15, bsMid.Y+0.25, 0.24, 0.24, 8, true, true)
	mgalnAddCylinder(&bufs.spars, bsTip.X, bsTip.Z, bsTip.Y, bsTip.Y+2.4, 0.055, 0.035, 6, false, true)

	// Spritsail yardarm slung horizontally beneath bowsprit
	spritCtr := bsBase.add(bsMid.sub(bsBase).scale(0.86)).add(mgalnV3(0, -0.35, 0))
	spritHalfW := 3.4
	spritYaw := rng.rangeF(-0.10, 0.10)
	spritDir := mgalnRotY(mgalnV3(1, 0, 0), spritYaw)
	mgalnAddTube(&bufs.spars, spritCtr.sub(spritDir.scale(spritHalfW)), spritCtr.add(spritDir.scale(spritHalfW)), 0.09, 0.09, 8, true)
	// Billowing spritsail hanging from spritsail yard
	mgalnAddSquareSail(&bufs.sail, spritCtr, spritDir, spritHalfW*0.92, 2.5, sailFactor, style == mgalnStylePirate, rng)

	// Bobstay rigging from bowsprit underside back to cutwater
	mgalnAddTube(&bufs.rigging, bsMid.add(mgalnV3(0, -0.1, 0)), mgalnV3(0, 2.9, spec.zBow-0.6), 0.05, 0.05, 6, false)
	mgalnAddTube(&bufs.rigging, bsTip.add(mgalnV3(0, -0.1, 0)), mgalnV3(0, 4.4, spec.zBow+0.1), 0.04, 0.04, 6, false)

	// Bow Figurehead mounted beneath the bowsprit beakhead
	figBase := mgalnV3(0, spec.forecastleY-0.65, spec.zBow+1.55)
	switch style {
	case mgalnStylePirate:
		// Horned bone/iron skull-prow figurehead
		mgalnAddSphere(&bufs.gold, figBase.add(mgalnV3(0, 0.25, 0.45)), 0.48, 8, 10)
		mgalnAddBox(&bufs.gold, figBase.add(mgalnV3(0, -0.12, 0.56)), 0.28, 0.22, 0.24, 0)
		for _, side := range []float64{1.0, -1.0} {
			// Sweeping curved horns
			h0 := figBase.add(mgalnV3(side*0.32, 0.48, 0.35))
			h1 := figBase.add(mgalnV3(side*0.85, 0.95, 0.70))
			h2 := figBase.add(mgalnV3(side*0.65, 1.38, 1.15))
			mgalnAddTube(&bufs.gold, h0, h1, 0.11, 0.075, 6, true)
			mgalnAddTube(&bufs.gold, h1, h2, 0.075, 0.025, 6, true)
			// Dark eye sockets
			mgalnAddSphere(&bufs.hull, figBase.add(mgalnV3(side*0.18, 0.28, 0.84)), 0.12, 6, 8)
		}
	case mgalnStyleRoyal:
		// Sculpted gilded royal lion figurehead
		mgalnAddTube(&bufs.gold, figBase.add(mgalnV3(0, -0.45, -0.25)), figBase.add(mgalnV3(0, 0.32, 0.72)), 0.34, 0.28, 8, true)
		mgalnAddSphere(&bufs.gold, figBase.add(mgalnV3(0, 0.55, 0.92)), 0.38, 8, 10)
		// Crown & sweeping mane
		mgalnAddCylinder(&bufs.gold, figBase.X, figBase.Z+0.92, figBase.Y+0.85, figBase.Y+1.16, 0.22, 0.28, 6, true, true)
		for _, side := range []float64{1.0, -1.0} {
			mgalnAddTube(&bufs.gold, figBase.add(mgalnV3(side*0.24, 0.18, 0.58)), figBase.add(mgalnV3(side*0.28, -0.22, 1.12)), 0.11, 0.07, 6, true)
		}
	default: // treasure — grand gilded winged royal figurehead
		mgalnAddTube(&bufs.gold, figBase.add(mgalnV3(0, -0.55, -0.35)), figBase.add(mgalnV3(0, 0.52, 0.92)), 0.36, 0.24, 10, true)
		mgalnAddSphere(&bufs.gold, figBase.add(mgalnV3(0, 0.78, 1.08)), 0.30, 8, 10)
		// Crown halo
		mgalnAddCylinder(&bufs.gold, figBase.X, figBase.Z+1.08, figBase.Y+1.02, figBase.Y+1.36, 0.18, 0.28, 8, true, true)
		// Sweeping gilded angel wings curving back along the beakhead
		for _, side := range []float64{1.0, -1.0} {
			w0 := figBase.add(mgalnV3(side*0.26, 0.42, 0.78))
			w1 := figBase.add(mgalnV3(side*0.95, 0.82, -0.15))
			w2 := figBase.add(mgalnV3(side*0.72, 0.22, -0.65))
			mgalnAddTube(&bufs.gold, w0, w1, 0.14, 0.08, 6, true)
			mgalnAddTube(&bufs.gold, w1, w2, 0.10, 0.05, 6, true)
			mgalnAddTube(&bufs.gold, w0, w2, 0.11, 0.06, 6, true)
		}
	}
}

// ---------------------------------------------------------------------------
// 5. Three Stepped Masts, Fighting Tops, Yards, Sails, Shrouds & Flags
// ---------------------------------------------------------------------------

type mgalnMastSpec struct {
	z         float64
	baseY     float64
	lowerH    float64
	topH      float64
	gallantH  float64
	baseRad   float64
	yardHalfW [3]float64
	sailDrop  [3]float64
	isMizzen  bool
}

func mgalnBuildMastsAndRigging(bufs *mgalnBuffers, spec mgalnHullSpec, style string, sailFactor float64, rng *mgalnRNG) {
	scaleH := 1.0
	if style == mgalnStyleTreasure {
		scaleH = 1.08
	} else if style == mgalnStyleRoyal {
		scaleH = 1.04
	}

	masts := [3]mgalnMastSpec{
		// Foremast
		{
			z:         6.4,
			baseY:     spec.deckY,
			lowerH:    9.0 * scaleH,
			topH:      5.6 * scaleH,
			gallantH:  3.4 * scaleH,
			baseRad:   0.38,
			yardHalfW: [3]float64{5.8, 4.4, 2.9},
			sailDrop:  [3]float64{4.7, 3.6, 2.3},
		},
		// Mainmast (tallest, amidships)
		{
			z:         -0.2,
			baseY:     spec.deckY,
			lowerH:    10.8 * scaleH,
			topH:      6.6 * scaleH,
			gallantH:  4.0 * scaleH,
			baseRad:   0.44,
			yardHalfW: [3]float64{7.0, 5.3, 3.5},
			sailDrop:  [3]float64{5.6, 4.2, 2.7},
		},
		// Mizzenmast (aft on quarterdeck, with lateen sail + topsail)
		{
			z:         -7.8,
			baseY:     spec.quarterDeckY,
			lowerH:    7.2 * scaleH,
			topH:      4.8 * scaleH,
			gallantH:  2.8 * scaleH,
			baseRad:   0.32,
			yardHalfW: [3]float64{0, 3.6, 2.2},
			sailDrop:  [3]float64{0, 2.9, 1.8},
			isMizzen:  true,
		},
	}

	// Wind yaw trim for square yards (seeded gentle angle so silhouette looks alive)
	windYaw := rng.rangeF(0.10, 0.20)
	yardDir := mgalnRotY(mgalnV3(1, 0, 0), windYaw)
	tattered := style == mgalnStylePirate

	var fightingTopY [3]float64
	var mastTopY [3]float64

	for mi, m := range masts {
		y1 := m.baseY + m.lowerH
		y2 := y1 + m.topH
		y3 := y2 + m.gallantH
		fightingTopY[mi] = y1
		mastTopY[mi] = y3

		// Lower mast, topmast (slightly stepped forward), topgallant mast
		mgalnAddCylinder(&bufs.spars, 0, m.z, m.baseY, y1+0.6, m.baseRad, m.baseRad*0.76, 12, false, true)
		mgalnAddCylinder(&bufs.spars, 0, m.z+0.14, y1-0.4, y2+0.4, m.baseRad*0.64, m.baseRad*0.44, 10, true, true)
		mgalnAddCylinder(&bufs.spars, 0, m.z+0.24, y2-0.3, y3, m.baseRad*0.38, m.baseRad*0.20, 8, true, true)

		// Iron/brass mast hoops along lower mast
		for hy := m.baseY + 1.4; hy < y1-0.6; hy += 1.65 {
			r := mgalnLerp(m.baseRad, m.baseRad*0.76, (hy-m.baseY)/m.lowerH) + 0.025
			mgalnAddCylinder(&bufs.metal, 0, m.z, hy-0.06, hy+0.06, r, r, 10, true, true)
		}

		// Lower crow's-nest fighting top platform + protective railing
		mgalnAddFightingTop(bufs, m.z, y1, m.baseRad*3.4, style)
		// Upper crosstrees platform at topmast/topgallant junction
		mgalnAddFightingTop(bufs, m.z+0.14, y2, m.baseRad*2.1, style)

		// Masthead truck ball & waving masthead pennant/flag
		mgalnAddSphere(&bufs.gold, mgalnV3(0, y3+0.12, m.z+0.24), m.baseRad*0.45, 6, 8)
		mgalnBuildMastFlag(bufs, mgalnV3(0, y3-0.15, m.z+0.24), style, mi == 1)

		if !m.isMizzen {
			// Three square yards & billowing square sails (course, topsail, topgallant)
			yardYs := [3]float64{y1 - 0.55, y2 - 0.45, y3 - 0.55}
			yardZs := [3]float64{m.z + m.baseRad + 0.22, m.z + 0.14 + m.baseRad*0.64 + 0.18, m.z + 0.24 + m.baseRad*0.38 + 0.14}
			for yi := 0; yi < 3; yi++ {
				hw := m.yardHalfW[yi]
				ctr := mgalnV3(0, yardYs[yi], yardZs[yi])
				radCtr := 0.18 - float64(yi)*0.035
				radTip := radCtr * 0.48
				// Tapered yardarm (two halves from center to port & starboard tips)
				mgalnAddTube(&bufs.spars, ctr, ctr.add(yardDir.scale(hw)), radCtr, radTip, 8, true)
				mgalnAddTube(&bufs.spars, ctr, ctr.sub(yardDir.scale(hw)), radCtr, radTip, 8, true)
				// Lift ropes from masthead above to yardarm tips
				liftTop := mgalnV3(0, yardYs[yi]+m.sailDrop[yi]*0.62, m.z+0.15)
				mgalnAddTube(&bufs.rigging, liftTop, ctr.add(yardDir.scale(hw*0.86)), 0.03, 0.03, 5, false)
				mgalnAddTube(&bufs.rigging, liftTop, ctr.sub(yardDir.scale(hw*0.86)), 0.03, 0.03, 5, false)
				// Square sail
				mgalnAddSquareSail(&bufs.sail, ctr, yardDir, hw*0.92, m.sailDrop[yi], sailFactor, tattered, rng)
			}
		} else {
			// Mizzen Lateen Yard & Lateen Sail + Mizzen Topsail
			lateenFwd := mgalnV3(0.28, m.baseY+3.1, m.z+4.4)
			lateenAft := mgalnV3(-0.36, y1+4.2, m.z-6.4)
			mgalnAddTube(&bufs.spars, lateenFwd, lateenAft, 0.13, 0.08, 8, true)
			mgalnAddLateenSail(&bufs.sail, lateenFwd, lateenAft, mgalnV3(0, m.baseY+2.4, m.z-5.6), sailFactor, tattered)

			// Mizzen topsail yard above fighting top
			topCtr := mgalnV3(0, y2-0.45, m.z+0.36)
			hw := m.yardHalfW[1]
			mgalnAddTube(&bufs.spars, topCtr, topCtr.add(yardDir.scale(hw)), 0.13, 0.06, 8, true)
			mgalnAddTube(&bufs.spars, topCtr, topCtr.sub(yardDir.scale(hw)), 0.13, 0.06, 8, true)
			mgalnAddSquareSail(&bufs.sail, topCtr, yardDir, hw*0.90, m.sailDrop[1], sailFactor, tattered, rng)
		}

		// Standing Shrouds & Ratlines from hull chainwales up to fighting top
		mgalnBuildShrouds(bufs, spec, m.z, y1, m.baseRad*2.8)
	}

	// Centerline Forestays & Backstays connecting bowsprit -> fore -> main -> mizzen -> stern
	bsMid := mgalnV3(0, spec.forecastleY+2.75, spec.zBow+4.2)
	bsTip := mgalnV3(0, spec.forecastleY+4.55, spec.zBow+9.0)
	foreTop := mgalnV3(0, fightingTopY[0], masts[0].z)
	foreHead := mgalnV3(0, mastTopY[0]-1.2, masts[0].z+0.24)
	mainTop := mgalnV3(0, fightingTopY[1], masts[1].z)
	mainHead := mgalnV3(0, mastTopY[1]-1.4, masts[1].z+0.24)
	mizTop := mgalnV3(0, fightingTopY[2], masts[2].z)
	mizHead := mgalnV3(0, mastTopY[2]-1.0, masts[2].z+0.24)

	mgalnAddTube(&bufs.rigging, bsMid, foreTop, 0.06, 0.05, 6, false)
	mgalnAddTube(&bufs.rigging, bsTip, foreHead, 0.045, 0.04, 6, false)
	mgalnAddTube(&bufs.rigging, mgalnV3(0, spec.deckY+0.6, masts[0].z-0.3), mainTop, 0.06, 0.05, 6, false)
	mgalnAddTube(&bufs.rigging, foreTop, mainHead, 0.045, 0.04, 6, false)
	mgalnAddTube(&bufs.rigging, mgalnV3(0, spec.deckY+0.6, masts[1].z-0.3), mizTop, 0.05, 0.045, 6, false)
	mgalnAddTube(&bufs.rigging, mainTop, mizHead, 0.04, 0.035, 6, false)
	// Twin mizzen backstays to stern quarters
	for _, side := range []float64{1.0, -1.0} {
		mgalnAddTube(&bufs.rigging, mizHead, mgalnV3(side*2.1, spec.poopDeckY+0.4, spec.zStern+0.6), 0.038, 0.038, 5, false)
	}

	// Triangular Jib / Forestaysail rigged along the bowsprit-to-foremast stay
	if sailFactor > 0.08 {
		jibTack := bsMid.add(bsTip.sub(bsMid).scale(0.65))
		jibHead := foreTop.add(foreHead.sub(foreTop).scale(0.55))
		jibClew := mgalnV3(0.45*sailFactor, spec.forecastleY+1.9, spec.zBow-1.6)
		mgalnAddTriangularSail(&bufs.sail, jibTack, jibHead, jibClew, sailFactor)
	}
}

func mgalnAddFightingTop(bufs *mgalnBuffers, z, y, rad float64, style string) {
	// Ribbed timber crow's-nest platform
	mgalnAddCylinder(&bufs.spars, 0, z+0.08, y-0.14, y+0.06, rad*0.76, rad, 10, true, true)
	// Protective crow's-nest parapet rim
	rimSub := &bufs.trim
	if style == mgalnStyleTreasure {
		rimSub = &bufs.gold
	}
	const posts = 8
	for i := 0; i < posts; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(posts)
		a1 := float64(i+1) * 2 * math.Pi / float64(posts)
		p0 := mgalnV3(math.Cos(a0)*rad*0.95, y+0.55, z+0.08+math.Sin(a0)*rad*0.95)
		p1 := mgalnV3(math.Cos(a1)*rad*0.95, y+0.55, z+0.08+math.Sin(a1)*rad*0.95)
		mgalnAddTube(rimSub, p0, p1, 0.055, 0.055, 5, false)
		mgalnAddTube(&bufs.spars, mgalnV3(p0.X, y+0.04, p0.Z), p0, 0.04, 0.04, 5, false)
	}
}

func mgalnBuildShrouds(bufs *mgalnBuffers, spec mgalnHullSpec, mastZ, topY, topRad float64) {
	tMast := spec.zToT(mastZ)
	const numShrouds = 4
	for _, side := range []float64{1.0, -1.0} {
		// Projecting timber chainwale shelf on hull exterior
		cwPt := spec.skinPoint(tMast, 0.88, side)
		mgalnAddBox(&bufs.hull, mgalnV3(cwPt.X+side*0.24, cwPt.Y, mastZ-0.55), 0.30, 0.09, 1.55, 0)

		var bots [numShrouds]mgalnVec3
		var tops [numShrouds]mgalnVec3
		for i := 0; i < numShrouds; i++ {
			dz := -0.15 - float64(i)*0.72
			sz := mastZ + dz
			st := spec.zToT(sz)
			sp := spec.skinPoint(st, 0.88, side)
			bots[i] = mgalnV3(sp.X+side*0.36, sp.Y+0.06, sz)
			tops[i] = mgalnV3(side*topRad*0.58, topY-0.12, mastZ+dz*0.28)
			mgalnAddTube(&bufs.rigging, bots[i], tops[i], 0.042, 0.036, 5, false)
		}
		// Horizontal ratline ladder rungs across shrouds
		const rungs = 7
		for r := 1; r <= rungs; r++ {
			f := float64(r) / float64(rungs+1)
			p0 := bots[0].add(tops[0].sub(bots[0]).scale(f))
			p1 := bots[numShrouds-1].add(tops[numShrouds-1].sub(bots[numShrouds-1]).scale(f))
			mgalnAddTube(&bufs.rigging, p0, p1, 0.022, 0.022, 4, false)
		}
	}
}

// mgalnAddSquareSail generates a double-sided billowing square sail (or furled bundle when sailFactor <= 0.08).
func mgalnAddSquareSail(s *mgalnSubmesh, yardCtr, yardDir mgalnVec3, halfW, fullDrop, sailFactor float64, tattered bool, rng *mgalnRNG) {
	if sailFactor <= 0.08 {
		// Furled cylindrical sail bundle lashed tightly beneath the yardarm
		furledCtr := yardCtr.add(mgalnV3(0, -0.22, 0))
		mgalnAddTube(s, furledCtr.sub(yardDir.scale(halfW*0.92)), furledCtr.add(yardDir.scale(halfW*0.92)), 0.22, 0.16, 8, true)
		return
	}

	drop := fullDrop * (0.28 + 0.72*sailFactor)
	belly := fullDrop * (0.14 + 0.30*sailFactor)
	windFwd := mgalnV3(0, 1, 0).cross(yardDir).norm()
	if windFwd.Z < 0 {
		windFwd = windFwd.scale(-1)
	}

	const uSegs = 10
	const vSegs = 7
	// Precompute jagged tatter offsets along lower edge for pirate style
	var tatterDrop [uSegs + 1]float64
	if tattered {
		for ui := 0; ui <= uSegs; ui++ {
			tatterDrop[ui] = rng.rangeF(-0.22, 0.16) * drop
		}
	}

	grid := make([][]mgalnVec3, vSegs+1)
	for vi := 0; vi <= vSegs; vi++ {
		vf := float64(vi) / float64(vSegs)
		grid[vi] = make([]mgalnVec3, uSegs+1)
		for ui := 0; ui <= uSegs; ui++ {
			uf := float64(ui)/float64(uSegs)*2 - 1 // -1 .. +1
			// Slight trapezoidal widening toward clews (bottom corners)
			widthScale := 1.0 + 0.09*vf
			// Classic arched roach cutout at bottom center + pirate tatter
			roach := 0.12 * drop * vf * (1.0 - uf*uf)
			tatter := 0.0
			if tattered && vi == vSegs {
				tatter = tatterDrop[ui]
			}
			yOff := -vf*drop + roach + tatter
			// Doubly-curved wind belly peaking at horizontal center and mid-height
			billow := belly * math.Sin(vf*math.Pi) * (0.35 + 0.65*math.Cos(uf*math.Pi*0.5))
			p := yardCtr.
				add(yardDir.scale(uf * halfW * widthScale)).
				add(mgalnV3(0, yOff, 0)).
				add(windFwd.scale(billow))
			grid[vi][ui] = p
		}
	}

	// Emit both front and back faces separated by a small thickness so both sides shade cleanly
	thick := 0.035
	for vi := 0; vi < vSegs; vi++ {
		for ui := 0; ui < uSegs; ui++ {
			a := grid[vi][ui]
			b := grid[vi][ui+1]
			c := grid[vi+1][ui+1]
			d := grid[vi+1][ui]
			u0, u1 := float64(ui)/float64(uSegs), float64(ui+1)/float64(uSegs)
			v0, v1 := float64(vi)/float64(vSegs), float64(vi+1)/float64(vSegs)
			// Front face (+windFwd)
			off := windFwd.scale(thick * 0.5)
			s.addQuadAuto(a.add(off), d.add(off), c.add(off), b.add(off), u0, v0, u1, v1)
			// Back face (-windFwd)
			offB := windFwd.scale(-thick * 0.5)
			s.addQuadAuto(a.add(offB), b.add(offB), c.add(offB), d.add(offB), u0, v0, u1, v1)
		}
	}
}

// mgalnAddLateenSail generates the billowing mizzen lateen sail (or furled bundle when sailFactor <= 0.08).
func mgalnAddLateenSail(s *mgalnSubmesh, yardFwd, yardAft, clewBase mgalnVec3, sailFactor float64, tattered bool) {
	if sailFactor <= 0.08 {
		mgalnAddTube(s, yardFwd.add(mgalnV3(0, -0.18, 0)), yardAft.add(mgalnV3(0, -0.18, 0)), 0.19, 0.14, 8, true)
		return
	}
	clew := mgalnV3(
		clewBase.X+0.95*sailFactor,
		mgalnLerp(yardAft.Y-1.2, clewBase.Y, 0.35+0.65*sailFactor),
		clewBase.Z,
	)
	if tattered {
		clew.Y += 0.35
	}
	mgalnAddTriangularSail(s, yardFwd, yardAft, clew, sailFactor)
}

func mgalnAddTriangularSail(s *mgalnSubmesh, p0, p1, p2 mgalnVec3, sailFactor float64) {
	const segs = 6
	faceN := p1.sub(p0).cross(p2.sub(p0)).norm()
	if faceN.X < 0 {
		faceN = faceN.scale(-1)
	}
	belly := 0.85 * sailFactor
	thick := 0.03

	eval := func(u, v float64) mgalnVec3 {
		// Barycentric interpolation over triangle (u >= 0, v >= 0, u+v <= 1)
		w := 1.0 - u - v
		p := p0.scale(w).add(p1.scale(u)).add(p2.scale(v))
		b := 27.0 * u * v * w // peaks at 1.0 at centroid
		return p.add(faceN.scale(belly * b))
	}

	offF := faceN.scale(thick * 0.5)
	offB := faceN.scale(-thick * 0.5)
	for i := 0; i < segs; i++ {
		for j := 0; j < segs-i; j++ {
			u0 := float64(i) / float64(segs)
			v0 := float64(j) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			v1 := float64(j+1) / float64(segs)

			a := eval(u0, v0)
			b := eval(u1, v0)
			c := eval(u0, v1)
			s.addTriAuto(a.add(offF), b.add(offF), c.add(offF))
			s.addTriAuto(a.add(offB), c.add(offB), b.add(offB))

			if i+j+1 < segs {
				d := eval(u1, v1)
				s.addTriAuto(b.add(offF), d.add(offF), c.add(offF))
				s.addTriAuto(b.add(offB), c.add(offB), d.add(offB))
			}
		}
	}
}

func mgalnBuildMastFlag(bufs *mgalnBuffers, hoistTop mgalnVec3, style string, isMain bool) {
	length := 2.4
	height := 0.95
	if isMain {
		length = 3.4
		height = 1.35
	}
	switch style {
	case mgalnStylePirate:
		// Dark-charcoal pirate pennant with bone-white skull/cross emblem on mainmast
		mgalnAddWavingFlag(&bufs.sail, hoistTop, mgalnV3(0, 0, -1), length, height, true)
		if isMain {
			emblemCtr := hoistTop.add(mgalnV3(0, -height*0.48, -length*0.36))
			mgalnAddSphere(&bufs.gold, emblemCtr.add(mgalnV3(0, 0.14, 0)), 0.22, 6, 8)
			mgalnAddTube(&bufs.gold, emblemCtr.add(mgalnV3(0, -0.22, -0.34)), emblemCtr.add(mgalnV3(0, 0.12, 0.34)), 0.055, 0.055, 5, true)
			mgalnAddTube(&bufs.gold, emblemCtr.add(mgalnV3(0, 0.12, -0.34)), emblemCtr.add(mgalnV3(0, -0.22, 0.34)), 0.055, 0.055, 5, true)
		}
	case mgalnStyleRoyal:
		mgalnAddWavingFlag(&bufs.trim, hoistTop, mgalnV3(0, 0, -1), length*1.15, height*0.85, false)
	default: // treasure — crimson & gold royal banner
		mgalnAddWavingFlag(&bufs.trim, hoistTop, mgalnV3(0, 0, -1), length*1.1, height, false)
		mgalnAddWavingFlag(&bufs.gold, hoistTop.add(mgalnV3(0, -height*0.35, -0.15)), mgalnV3(0, 0, -1), length*0.85, height*0.26, false)
	}
}

func mgalnAddWavingFlag(s *mgalnSubmesh, hoistTop, dir mgalnVec3, length, height float64, swallowtail bool) {
	const segs = 6
	d := dir.norm()
	side := mgalnV3(1, 0, 0)
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		wave0 := 0.22 * math.Sin(u0*math.Pi*2.0) * u0
		wave1 := 0.22 * math.Sin(u1*math.Pi*2.0) * u1
		taper0 := 1.0 - 0.32*u0
		taper1 := 1.0 - 0.32*u1
		if swallowtail && i == segs-1 {
			taper1 = 0.25
		}
		top0 := hoistTop.add(d.scale(u0 * length)).add(side.scale(wave0))
		top1 := hoistTop.add(d.scale(u1 * length)).add(side.scale(wave1))
		bot0 := top0.add(mgalnV3(0, -height*taper0, 0))
		bot1 := top1.add(mgalnV3(0, -height*taper1, 0))
		off := side.scale(0.025)
		s.addQuadAuto(top0.add(off), top1.add(off), bot1.add(off), bot0.add(off), u0, 0, u1, 1)
		s.addQuadAuto(top0.sub(off), bot0.sub(off), bot1.sub(off), top1.sub(off), u0, 0, u1, 1)
	}
}

// ---------------------------------------------------------------------------
// 6. Broadside Rows of Bronze/Iron Cannon Barrels & Gunports
// ---------------------------------------------------------------------------

func mgalnBuildBroadsideCannons(bufs *mgalnBuffers, spec mgalnHullSpec, style string) {
	lowerCount := 6
	upperCount := 4
	if style == mgalnStyleRoyal || style == mgalnStyleTreasure {
		lowerCount = 7
		upperCount = 5
	}

	addDeckRow := func(count int, tLo, tHi, vFrac float64) {
		for i := 0; i < count; i++ {
			f := 0.5
			if count > 1 {
				f = float64(i) / float64(count-1)
			}
			t := mgalnLerp(tLo, tHi, f)
			for _, side := range []float64{1.0, -1.0} {
				portPt := spec.skinPoint(t, vFrac, side)
				// Gunport timber surround frame
				mgalnAddBox(&bufs.trim, portPt.add(mgalnV3(side*0.04, 0, 0)), 0.08, 0.34, 0.36, 0)
				// Raised open hinged gunport lid above port
				lidCtr := portPt.add(mgalnV3(side*0.24, 0.42, 0))
				mgalnAddBox(&bufs.hull, lidCtr, 0.24, 0.06, 0.34, 0)

				// Protruding tapered cannon barrel with cascabel & muzzle swell
				inPt := portPt.add(mgalnV3(-side*0.42, -0.04, 0))
				outPt := portPt.add(mgalnV3(side*1.05, 0.02, 0))
				mgalnAddTube(&bufs.metal, inPt, outPt, 0.17, 0.115, 10, true)
				// Muzzle astragal swell ring
				mgalnAddTube(&bufs.metal, outPt.add(mgalnV3(-side*0.14, 0, 0)), outPt.add(mgalnV3(side*0.03, 0, 0)), 0.145, 0.135, 10, true)
			}
		}
	}

	// Lower main broadside gun deck & upper weather gun deck
	addDeckRow(lowerCount, 0.18, 0.78, 0.58)
	addDeckRow(upperCount, 0.26, 0.70, 0.79)
}

// ---------------------------------------------------------------------------
// 7. Wooden Helm Wheel, Binnacle & Ship's Capstan
// ---------------------------------------------------------------------------

func mgalnBuildDeckFurniture(bufs *mgalnBuffers, spec mgalnHullSpec, style string) {
	// Wooden Helm Wheel on the Quarterdeck
	wheelZ := -5.4
	wheelY := spec.quarterDeckY
	// Twin wheel stanchions & horizontal drum axle
	mgalnAddBox(&bufs.deck, mgalnV3(0, wheelY+0.55, wheelZ-0.28), 0.18, 0.55, 0.09, 0)
	mgalnAddBox(&bufs.deck, mgalnV3(0, wheelY+0.55, wheelZ+0.28), 0.18, 0.55, 0.09, 0)
	axleCtr := mgalnV3(0, wheelY+0.96, wheelZ)
	mgalnAddTube(&bufs.deck, axleCtr.add(mgalnV3(0, 0, -0.34)), axleCtr.add(mgalnV3(0, 0, 0.34)), 0.12, 0.12, 10, true)

	// Circular helm wheel rim + 8 radial spokes with turned handles
	wheelPlaneZ := wheelZ - 0.30
	wheelRad := 0.64
	const rimSegs = 12
	for i := 0; i < rimSegs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(rimSegs)
		a1 := float64(i+1) * 2 * math.Pi / float64(rimSegs)
		p0 := mgalnV3(math.Cos(a0)*wheelRad, axleCtr.Y+math.Sin(a0)*wheelRad, wheelPlaneZ)
		p1 := mgalnV3(math.Cos(a1)*wheelRad, axleCtr.Y+math.Sin(a1)*wheelRad, wheelPlaneZ)
		mgalnAddTube(&bufs.deck, p0, p1, 0.055, 0.055, 6, false)
	}
	hub := mgalnV3(0, axleCtr.Y, wheelPlaneZ)
	mgalnAddSphere(&bufs.gold, hub, 0.13, 6, 8)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		tip := mgalnV3(ca*(wheelRad+0.22), axleCtr.Y+sa*(wheelRad+0.22), wheelPlaneZ)
		mgalnAddTube(&bufs.trim, hub, tip, 0.036, 0.032, 6, true)
	}

	// Compass binnacle cabinet right ahead of the helm wheel
	mgalnAddBox(&bufs.deck, mgalnV3(0, wheelY+0.54, wheelZ+0.95), 0.34, 0.54, 0.28, 0)
	mgalnAddSphere(&bufs.gold, mgalnV3(0, wheelY+1.16, wheelZ+0.95), 0.20, 8, 10)

	// Ship's Capstan on the Main Deck (for hoisting anchors & heavy yards)
	capZ := 3.1
	capY := spec.deckY
	// Base pawl rim
	mgalnAddCylinder(&bufs.metal, 0, capZ, capY, capY+0.12, 0.72, 0.66, 12, true, true)
	// Waisted octagonal capstan drum (lower flare + upper flare)
	mgalnAddCylinder(&bufs.deck, 0, capZ, capY+0.12, capY+0.62, 0.56, 0.38, 8, false, false)
	mgalnAddCylinder(&bufs.deck, 0, capZ, capY+0.62, capY+1.08, 0.38, 0.54, 8, false, true)
	// Capstan drumhead with iron/gold binding band
	bandSub := &bufs.metal
	if style == mgalnStyleTreasure {
		bandSub = &bufs.gold
	}
	mgalnAddCylinder(bandSub, 0, capZ, capY+1.08, capY+1.34, 0.58, 0.56, 10, true, true)
	// 6 radiating wooden capstan bars
	for b := 0; b < 6; b++ {
		ang := float64(b) * math.Pi / 3.0
		p0 := mgalnV3(math.Cos(ang)*0.48, capY+1.21, capZ+math.Sin(ang)*0.48)
		p1 := mgalnV3(math.Cos(ang)*1.55, capY+1.21, capZ+math.Sin(ang)*1.55)
		mgalnAddTube(&bufs.spars, p0, p1, 0.055, 0.045, 6, true)
	}
}
