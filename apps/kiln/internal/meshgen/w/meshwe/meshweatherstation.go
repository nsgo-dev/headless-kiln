package meshwe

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
	mwstStyleStevenson = "stevenson"
	mwstStyleAlpine    = "alpine"
	mwstStylePlanetary = "planetary"

	mwstDefaultStyle   = mwstStyleStevenson
	mwstDefaultHeading = 35.0
	mwstDefaultSeed    = int64(1)

	mwstMinDim = 0.2
	mwstMaxDim = 50.0
)

var MeshweatherstationCommand = &clikit.Command{
	Name:    "meshweatherstation",
	Summary: "Generate procedural meteorological weather station GLBs (stevenson, alpine, planetary)",
	Define:  mwstDefine,
}

type mwstOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Heading float64
	Beacon  bool
	Seed    int64
}

type mwstReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Heading   float64    `json:"heading"`
	Beacon    bool       `json:"beacon"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwstResult struct {
	clikit.Result
	mwstReport
}

func mwstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		heading float64
		beacon  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mwstDefaultStyle, "weather station `style`: stevenson, alpine, or planetary")
	fs.Float64Var(&width, "width", 0, "overall station footprint width in `metres` (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "overall station footprint depth in `metres` (0 = style default)")
	fs.Float64Var(&height, "height", 0, "total station mast height in `metres` (0 = style default)")
	fs.Float64Var(&heading, "heading", mwstDefaultHeading, "wind vane and sensor head azimuth in `degrees`")
	fs.BoolVar(&beacon, "beacon", true, "include emissive status beacon and telemetry indicator LEDs")
	fs.Int64Var(&seed, "seed", mwstDefaultSeed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh weatherstation takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh weatherstation needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mwstValidStyle(styleNorm) {
			return clikit.Usagef("-style must be stevenson, alpine, or planetary, got %q", style)
		}
		if err := mwstValidateDim("-width", width); err != nil {
			return err
		}
		if err := mwstValidateDim("-depth", depth); err != nil {
			return err
		}
		if err := mwstValidateDim("-height", height); err != nil {
			return err
		}
		if !mwstIsFinite(heading) {
			return clikit.Usagef("-heading must be finite, got %v", heading)
		}

		opts := mwstOptions{
			Style:   styleNorm,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Heading: heading,
			Beacon:  beacon,
			Seed:    seed,
		}

		rep, err := mwstWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwstResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshweatherstation"},
			mwstReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, w=%.3gm, d=%.3gm, h=%.3gm, heading=%.1fdeg, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Heading, len(rep.Materials), rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwstValidStyle(s string) bool {
	switch s {
	case mwstStyleStevenson, mwstStyleAlpine, mwstStylePlanetary:
		return true
	default:
		return false
	}
}

func mwstValidateDim(flagName string, v float64) error {
	if !mwstIsFinite(v) {
		return clikit.Usagef("%s must be finite, got %v", flagName, v)
	}
	if v == 0 {
		return nil
	}
	if v < mwstMinDim || v > mwstMaxDim {
		return clikit.Usagef("%s must be 0 or in [%.1f, %.1f], got %v", flagName, mwstMinDim, mwstMaxDim, v)
	}
	return nil
}

func mwstIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// ---------------------------------------------------------------------------
// Deterministic RNG (SplitMix64)
// ---------------------------------------------------------------------------

type mwstRNG struct {
	state uint64
}

func mwstNewRNG(seed int64) *mwstRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mwstRNG{state: s}
}

func (r *mwstRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwstRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mwstRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// ---------------------------------------------------------------------------
// Submeshes & PBR Material Palette
// ---------------------------------------------------------------------------

type mwstSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mwstBuffers struct {
	housing  mwstSubmesh // painted matte white wood / aluminum / ceramic enclosure
	steel    mwstSubmesh // brushed stainless / galvanized steel mast, tripod, struts
	concrete mwstSubmesh // weathered concrete pad / dark anchor footpads
	copper   mwstSubmesh // copper rain gauge / brass hardware fittings
	solar    mwstSubmesh // dark photovoltaic solar blue panels / collector faces
	foil     mwstSubmesh // gold Kapton thermal foil / insulation wrap
	beacon   mwstSubmesh // emissive status beacon dome & telemetry LEDs
}

func (b *mwstBuffers) all() []*mwstSubmesh {
	return []*mwstSubmesh{
		&b.housing,
		&b.steel,
		&b.concrete,
		&b.copper,
		&b.solar,
		&b.foil,
		&b.beacon,
	}
}

func mwstSRGBToLinear(r, g, b float64) [3]float32 {
	conv := func(c float64) float32 {
		if c <= 0.04045 {
			return float32(c / 12.92)
		}
		return float32(math.Pow((c+0.055)/1.055, 2.4))
	}
	return [3]float32{conv(r), conv(g), conv(b)}
}

func mwstHexLinear(hex string) [3]float32 {
	h := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(h) != 6 {
		return [3]float32{0.5, 0.5, 0.5}
	}
	var rv, gv, bv uint64
	fmt.Sscanf(h, "%02x%02x%02x", &rv, &gv, &bv)
	return mwstSRGBToLinear(float64(rv)/255.0, float64(gv)/255.0, float64(bv)/255.0)
}

func mwstMaterialsForStyle(style string) [7]scenemodel.Material {
	makeMat := func(name, hex string, rough, metal float32) scenemodel.Material {
		c := mwstHexLinear(hex)
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 1},
			Roughness: rough,
			Metallic:  metal,
		}
	}
	makeEmissive := func(name, hex string, gain float32) scenemodel.Material {
		c := mwstHexLinear(hex)
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 1},
			Emissive:  math3d.Vec3{X: c[0] * gain, Y: c[1] * gain, Z: c[2] * gain},
			Roughness: 0.14,
			Metallic:  0.08,
		}
	}

	var housing, steel, concrete, copper, solar, foil, beacon scenemodel.Material
	switch style {
	case mwstStyleAlpine:
		housing = makeMat("weatherstation_housing_white_alu", "#edf0f3", 0.44, 0.32)
		steel = makeMat("weatherstation_brushed_steel", "#b4bcc4", 0.32, 0.88)
		concrete = makeMat("weatherstation_anchor_base", "#52565c", 0.84, 0.14)
		copper = makeMat("weatherstation_brass_fittings", "#c28e48", 0.34, 0.86)
		solar = makeMat("weatherstation_solar_blue", "#152b4f", 0.18, 0.26)
		foil = makeMat("weatherstation_kapton_foil", "#d8a434", 0.24, 0.92)
		beacon = makeEmissive("weatherstation_beacon_led", "#ff6a22", 2.8)
	case mwstStylePlanetary:
		housing = makeMat("weatherstation_ceramic_hull", "#d6dae0", 0.38, 0.46)
		steel = makeMat("weatherstation_titanium_steel", "#9ea7b2", 0.28, 0.90)
		concrete = makeMat("weatherstation_dark_chassis", "#343a42", 0.62, 0.44)
		copper = makeMat("weatherstation_copper_bus", "#b86b42", 0.30, 0.88)
		solar = makeMat("weatherstation_collector_blue", "#132645", 0.16, 0.30)
		foil = makeMat("weatherstation_gold_kapton", "#e2ad32", 0.22, 0.94)
		beacon = makeEmissive("weatherstation_beacon_cyan", "#26e8ff", 3.2)
	default: // stevenson
		housing = makeMat("weatherstation_white_wood", "#f0eee8", 0.76, 0.04)
		steel = makeMat("weatherstation_galvanized_steel", "#a8b0b8", 0.36, 0.84)
		concrete = makeMat("weatherstation_weathered_concrete", "#878882", 0.90, 0.03)
		copper = makeMat("weatherstation_copper_gauge", "#b86d43", 0.32, 0.88)
		solar = makeMat("weatherstation_dark_recess", "#242a30", 0.80, 0.10)
		foil = makeMat("weatherstation_brass_trim", "#c99b44", 0.30, 0.88)
		beacon = makeEmissive("weatherstation_status_led", "#30e860", 2.4)
	}

	return [7]scenemodel.Material{housing, steel, concrete, copper, solar, foil, beacon}
}

// ---------------------------------------------------------------------------
// Build Pipeline & GLB Export
// ---------------------------------------------------------------------------

func mwstBuild(opts mwstOptions) (*scenemodel.Built, mwstReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mwstDefaultStyle
	}
	if !mwstValidStyle(style) {
		return nil, mwstReport{}, fmt.Errorf("gen mesh weatherstation: unsupported style %q", opts.Style)
	}
	if err := mwstValidateDim("width", opts.Width); err != nil {
		return nil, mwstReport{}, err
	}
	if err := mwstValidateDim("depth", opts.Depth); err != nil {
		return nil, mwstReport{}, err
	}
	if err := mwstValidateDim("height", opts.Height); err != nil {
		return nil, mwstReport{}, err
	}
	if !mwstIsFinite(opts.Heading) {
		return nil, mwstReport{}, fmt.Errorf("gen mesh weatherstation: heading must be finite, got %v", opts.Heading)
	}

	var bufs mwstBuffers
	rng := mwstNewRNG(opts.Seed)
	headingRad := opts.Heading * math.Pi / 180.0

	switch style {
	case mwstStyleStevenson:
		mwstBuildStevenson(&bufs, rng, headingRad, opts.Beacon)
	case mwstStyleAlpine:
		mwstBuildAlpine(&bufs, rng, headingRad, opts.Beacon)
	case mwstStylePlanetary:
		mwstBuildPlanetary(&bufs, rng, headingRad, opts.Beacon)
	}

	if !opts.Beacon {
		bufs.beacon = mwstSubmesh{}
	}

	// Ground cleanly at y=0 and compute natural extents before applying dimension overrides.
	allSubs := bufs.all()
	bMin, bMax := mwstComputeBounds(allSubs)
	if mwstIsFinite(bMin[1]) {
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
		bMin, bMax = mwstComputeBounds(allSubs)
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
		mwstScaleSubs(allSubs, sx, sy, sz)
		bMin, bMax = mwstComputeBounds(allSubs)
	}

	mats := mwstMaterialsForStyle(style)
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
	node := scene3d.NewNode("weatherstation")
	if err := root.AddChild(node); err != nil {
		return nil, mwstReport{}, fmt.Errorf("gen mesh weatherstation: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"weatherstation": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "weatherstation",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mwstReport{
		Style:     style,
		Width:     mwstCleanFloat(bMax[0] - bMin[0]),
		Depth:     mwstCleanFloat(bMax[2] - bMin[2]),
		Height:    mwstCleanFloat(bMax[1] - bMin[1]),
		Heading:   opts.Heading,
		Beacon:    opts.Beacon,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mwstCleanVec3(bMin),
		BoundsMax: mwstCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwstWriteGLB(outPath string, opts mwstOptions) (mwstReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwstReport{}, errors.New("gen mesh weatherstation: output path is required")
	}
	built, rep, err := mwstBuild(opts)
	if err != nil {
		return mwstReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwstReport{}, fmt.Errorf("gen mesh weatherstation: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwstReport{}, fmt.Errorf("gen mesh weatherstation: mkdir: %w", err)
	}
	if err := mwstWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwstReport{}, fmt.Errorf("gen mesh weatherstation: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mwstWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshweatherstation-*.tmp")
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

func mwstComputeBounds(subs []*mwstSubmesh) ([3]float64, [3]float64) {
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

func mwstScaleSubs(subs []*mwstSubmesh, sx, sy, sz float64) {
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

func mwstCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e5) / 1e5
}

func mwstCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwstCleanFloat(v[0]), mwstCleanFloat(v[1]), mwstCleanFloat(v[2])}
}

// ---------------------------------------------------------------------------
// Math & Geometry Primitives
// ---------------------------------------------------------------------------

type mwstVec3 struct{ X, Y, Z float64 }

func mwstV3(x, y, z float64) mwstVec3 { return mwstVec3{X: x, Y: y, Z: z} }

func (v mwstVec3) add(o mwstVec3) mwstVec3 { return mwstVec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z} }
func (v mwstVec3) sub(o mwstVec3) mwstVec3 { return mwstVec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z} }
func (v mwstVec3) scale(s float64) mwstVec3 {
	return mwstVec3{v.X * s, v.Y * s, v.Z * s}
}
func (v mwstVec3) dot(o mwstVec3) float64 { return v.X*o.X + v.Y*o.Y + v.Z*o.Z }
func (v mwstVec3) cross(o mwstVec3) mwstVec3 {
	return mwstVec3{
		v.Y*o.Z - v.Z*o.Y,
		v.Z*o.X - v.X*o.Z,
		v.X*o.Y - v.Y*o.X,
	}
}
func (v mwstVec3) len() float64 { return math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z) }
func (v mwstVec3) norm() mwstVec3 {
	l := v.len()
	if l < 1e-12 {
		return mwstVec3{0, 1, 0}
	}
	return mwstVec3{v.X / l, v.Y / l, v.Z / l}
}
func (v mwstVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.X), Y: float32(v.Y), Z: float32(v.Z)}
}

func mwstRotY(v mwstVec3, ang float64) mwstVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mwstVec3{X: v.X*c - v.Z*s, Y: v.Y, Z: v.X*s + v.Z*c}
}

func mwstRotX(v mwstVec3, ang float64) mwstVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mwstVec3{X: v.X, Y: v.Y*c - v.Z*s, Z: v.Y*s + v.Z*c}
}

func mwstRotZ(v mwstVec3, ang float64) mwstVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mwstVec3{X: v.X*c - v.Y*s, Y: v.X*s + v.Y*c, Z: v.Z}
}

func (s *mwstSubmesh) addVert(p, n mwstVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, p.to32())
	s.normals = append(s.normals, nn.to32())
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mwstSubmesh) addQuad(a, b, c, d mwstVec3, n mwstVec3) {
	i0 := s.addVert(a, n, 0, 0)
	i1 := s.addVert(b, n, 1, 0)
	i2 := s.addVert(c, n, 1, 1)
	i3 := s.addVert(d, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mwstSubmesh) addTri(a, b, c mwstVec3, n mwstVec3) {
	i0 := s.addVert(a, n, 0, 0)
	i1 := s.addVert(b, n, 1, 0)
	i2 := s.addVert(c, n, 0.5, 1)
	s.indices = append(s.indices, i0, i1, i2)
}

// mwstAddBox adds a box centered at center with half-extents (hx, hy, hz) and yaw around Y.
func mwstAddBox(s *mwstSubmesh, center mwstVec3, hx, hy, hz, yaw float64) {
	mwstAddBoxTilted(s, center, hx, hy, hz, 0, yaw)
}

// mwstAddBoxTilted adds a box pitched around X by pitchRad, then yawed around Y by yawRad.
func mwstAddBoxTilted(s *mwstSubmesh, center mwstVec3, hx, hy, hz, pitchRad, yawRad float64) {
	xform := func(v mwstVec3) mwstVec3 {
		return mwstRotY(mwstRotX(v, pitchRad), yawRad).add(center)
	}
	xformN := func(v mwstVec3) mwstVec3 {
		return mwstRotY(mwstRotX(v, pitchRad), yawRad).norm()
	}

	p := [8]mwstVec3{
		xform(mwstV3(-hx, -hy, -hz)), // 0
		xform(mwstV3(+hx, -hy, -hz)), // 1
		xform(mwstV3(+hx, +hy, -hz)), // 2
		xform(mwstV3(-hx, +hy, -hz)), // 3
		xform(mwstV3(-hx, -hy, +hz)), // 4
		xform(mwstV3(+hx, -hy, +hz)), // 5
		xform(mwstV3(+hx, +hy, +hz)), // 6
		xform(mwstV3(-hx, +hy, +hz)), // 7
	}

	s.addQuad(p[4], p[5], p[6], p[7], xformN(mwstV3(0, 0, 1)))  // +Z
	s.addQuad(p[1], p[0], p[3], p[2], xformN(mwstV3(0, 0, -1))) // -Z
	s.addQuad(p[5], p[1], p[2], p[6], xformN(mwstV3(1, 0, 0)))  // +X
	s.addQuad(p[0], p[4], p[7], p[3], xformN(mwstV3(-1, 0, 0))) // -X
	s.addQuad(p[7], p[6], p[2], p[3], xformN(mwstV3(0, 1, 0)))  // +Y
	s.addQuad(p[0], p[1], p[5], p[4], xformN(mwstV3(0, -1, 0))) // -Y
}

// mwstAddBoxBasis adds a box using an explicit orthonormal basis (right, up, fwd).
func mwstAddBoxBasis(s *mwstSubmesh, center, right, up, fwd mwstVec3, hx, hy, hz float64) {
	r := right.norm()
	u := up.norm()
	f := fwd.norm()
	pt := func(x, y, z float64) mwstVec3 {
		return center.add(r.scale(x)).add(u.scale(y)).add(f.scale(z))
	}
	p := [8]mwstVec3{
		pt(-hx, -hy, -hz),
		pt(+hx, -hy, -hz),
		pt(+hx, +hy, -hz),
		pt(-hx, +hy, -hz),
		pt(-hx, -hy, +hz),
		pt(+hx, -hy, +hz),
		pt(+hx, +hy, +hz),
		pt(-hx, +hy, +hz),
	}
	s.addQuad(p[4], p[5], p[6], p[7], f)
	s.addQuad(p[1], p[0], p[3], p[2], f.scale(-1))
	s.addQuad(p[5], p[1], p[2], p[6], r)
	s.addQuad(p[0], p[4], p[7], p[3], r.scale(-1))
	s.addQuad(p[7], p[6], p[2], p[3], u)
	s.addQuad(p[0], p[1], p[5], p[4], u.scale(-1))
}

// mwstAddCylinder adds a vertical tapered cylinder between y0 and y1 centered at (cx, cz).
func mwstAddCylinder(s *mwstSubmesh, cx, cz, y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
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
		n := mwstV3(ca*nr, ny, sa*nr).norm()
		s.addVert(mwstV3(cx+ca*r0, y0, cz+sa*r0), n, u, 0)
		s.addVert(mwstV3(cx+ca*r1, y1, cz+sa*r1), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		s.indices = append(s.indices, a, b, d, a, d, c)
	}

	if capBot && r0 > 1e-6 {
		nBot := mwstV3(0, -1, 0)
		ctr := s.addVert(mwstV3(cx, y0, cz), nBot, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mwstV3(cx+ca*r0, y0, cz+sa*r0), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, ctr, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if capTop && r1 > 1e-6 {
		nTop := mwstV3(0, 1, 0)
		ctr := s.addVert(mwstV3(cx, y1, cz), nTop, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mwstV3(cx+ca*r1, y1, cz+sa*r1), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, ctr, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// mwstAddTube connects p0 to p1 with a tapered circular tube.
func mwstAddTube(s *mwstSubmesh, p0, p1 mwstVec3, r0, r1 float64, segs int, capped bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-7 {
		return
	}
	if segs < 3 {
		segs = 3
	}
	dir := axis.scale(1.0 / length)
	ref := mwstV3(0, 1, 0)
	if math.Abs(dir.dot(ref)) > 0.95 {
		ref = mwstV3(1, 0, 0)
	}
	uVec := dir.cross(ref).norm()
	vVec := dir.cross(uVec).norm()

	dr := r0 - r1
	sl := math.Sqrt(length*length + dr*dr)
	nAxial := dr / sl
	nRad := length / sl

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		uf := float64(i) / float64(segs)
		ang := uf * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uVec.scale(ca).add(vVec.scale(sa))
		n := radial.scale(nRad).add(dir.scale(nAxial)).norm()
		s.addVert(p0.add(radial.scale(r0)), n, uf, 0)
		s.addVert(p1.add(radial.scale(r1)), n, uf, 1)
	}
	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		s.indices = append(s.indices, a, c, d, a, d, b)
	}

	if capped {
		if r0 > 1e-6 {
			n0 := dir.scale(-1)
			ctr := s.addVert(p0, n0, 0.5, 0.5)
			start := uint32(len(s.positions))
			for i := 0; i <= segs; i++ {
				ang := float64(i) * 2 * math.Pi / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				radial := uVec.scale(ca).add(vVec.scale(sa))
				s.addVert(p0.add(radial.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				s.indices = append(s.indices, ctr, start+uint32(i+1), start+uint32(i))
			}
		}
		if r1 > 1e-6 {
			ctr := s.addVert(p1, dir, 0.5, 0.5)
			start := uint32(len(s.positions))
			for i := 0; i <= segs; i++ {
				ang := float64(i) * 2 * math.Pi / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				radial := uVec.scale(ca).add(vVec.scale(sa))
				s.addVert(p1.add(radial.scale(r1)), dir, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				s.indices = append(s.indices, ctr, start+uint32(i), start+uint32(i+1))
			}
		}
	}
}

// mwstAddSphere adds a UV sphere centered at center with radius r.
func mwstAddSphere(s *mwstSubmesh, center mwstVec3, r float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	baseIdx := uint32(len(s.positions))
	for j := 0; j <= rings; j++ {
		vf := float64(j) / float64(rings)
		phi := vf * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			uf := float64(i) / float64(segs)
			theta := uf * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := mwstV3(sp*ct, cp, sp*st)
			p := center.add(n.scale(r))
			s.addVert(p, n, uf, vf)
		}
	}
	stride := uint32(segs + 1)
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := baseIdx + uint32(j)*stride + uint32(i)
			b := a + stride
			c := a + 1
			d := b + 1
			s.indices = append(s.indices, a, d, b, a, c, d)
		}
	}
}

// mwstAddLathe revolves a 2D (radius, y) profile around the vertical axis at (cx, cz).
func mwstAddLathe(s *mwstSubmesh, cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	baseIdx := uint32(len(s.positions))
	rows := len(profile)
	for j := 0; j < rows; j++ {
		r := profile[j][0]
		y := profile[j][1]
		var dr, dy float64
		if j == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if j == rows-1 {
			dr = profile[rows-1][0] - profile[rows-2][0]
			dy = profile[rows-1][1] - profile[rows-2][1]
		} else {
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		// Outward normal in (r, y) plane for upward-going profile: (dy, -dr)
		nl := math.Sqrt(dr*dr + dy*dy)
		nr, ny := 1.0, 0.0
		if nl > 1e-9 {
			nr = dy / nl
			ny = -dr / nl
		}
		vf := float64(j) / float64(rows-1)
		for i := 0; i <= segs; i++ {
			uf := float64(i) / float64(segs)
			ang := uf * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mwstV3(cx+ca*r, y, cz+sa*r)
			n := mwstV3(ca*nr, ny, sa*nr).norm()
			s.addVert(p, n, uf, vf)
		}
	}
	stride := uint32(segs + 1)
	for j := 0; j < rows-1; j++ {
		for i := 0; i < segs; i++ {
			a := baseIdx + uint32(j)*stride + uint32(i)
			b := a + stride
			c := a + 1
			d := b + 1
			s.indices = append(s.indices, a, b, d, a, d, c)
		}
	}
}

// mwstAddCup adds a double-sided hemispherical anemometer cup whose open mouth faces dir.
func mwstAddCup(s *mwstSubmesh, center, dir mwstVec3, radius float64, rings, segs int) {
	f := dir.norm()
	ref := mwstV3(0, 1, 0)
	if math.Abs(f.dot(ref)) > 0.95 {
		ref = mwstV3(1, 0, 0)
	}
	uVec := f.cross(ref).norm()
	vVec := f.cross(uVec).norm()

	emitShell := func(r float64, flip bool) {
		baseIdx := uint32(len(s.positions))
		for j := 0; j <= rings; j++ {
			vf := float64(j) / float64(rings)
			// phi from 0 (back apex, -f) to pi/2 (mouth rim)
			phi := vf * (math.Pi * 0.5)
			sp, cp := math.Sin(phi), math.Cos(phi)
			for i := 0; i <= segs; i++ {
				uf := float64(i) / float64(segs)
				ang := uf * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				localDir := uVec.scale(sp * ca).add(vVec.scale(sp * sa)).add(f.scale(-cp))
				p := center.add(localDir.scale(r))
				n := localDir
				if flip {
					n = localDir.scale(-1)
				}
				s.addVert(p, n, uf, vf)
			}
		}
		stride := uint32(segs + 1)
		for j := 0; j < rings; j++ {
			for i := 0; i < segs; i++ {
				a := baseIdx + uint32(j)*stride + uint32(i)
				b := a + stride
				c := a + 1
				d := b + 1
				if flip {
					s.indices = append(s.indices, a, d, b, a, c, d)
				} else {
					s.indices = append(s.indices, a, d, b, a, c, d)
				}
			}
		}
	}

	emitShell(radius, false)
	emitShell(radius*0.86, true)
}

// ---------------------------------------------------------------------------
// Shared Meteorological Instrument Sub-Assemblies
// ---------------------------------------------------------------------------

// mwstAddAnemometer builds a 3-cup spinning anemometer centered at basePos.
func mwstAddAnemometer(steel, accent *mwstSubmesh, basePos mwstVec3, scale, spinPhase float64) {
	// Vertical spindle & bearing housing
	mwstAddCylinder(steel, basePos.X, basePos.Z, basePos.Y, basePos.Y+0.14*scale, 0.016*scale, 0.014*scale, 10, true, true)
	mwstAddCylinder(accent, basePos.X, basePos.Z, basePos.Y+0.13*scale, basePos.Y+0.18*scale, 0.022*scale, 0.018*scale, 10, true, true)
	hubY := basePos.Y + 0.16*scale
	hub := mwstV3(basePos.X, hubY, basePos.Z)

	armLen := 0.13 * scale
	cupR := 0.038 * scale
	for k := 0; k < 3; k++ {
		ang := spinPhase + float64(k)*(2*math.Pi/3.0)
		radDir := mwstV3(math.Cos(ang), 0, math.Sin(ang))
		tanDir := mwstV3(-math.Sin(ang), 0, math.Cos(ang))
		tip := hub.add(radDir.scale(armLen))
		mwstAddTube(steel, hub, tip, 0.0045*scale, 0.004*scale, 6, true)
		mwstAddCup(accent, tip, tanDir, cupR, 5, 10)
	}
}

// mwstAddWindVane builds a directional wind vane oriented along headingRad.
func mwstAddWindVane(steel, accent *mwstSubmesh, basePos mwstVec3, scale, headingRad float64, withCardinals bool) {
	// Vertical bearing spindle
	mwstAddCylinder(steel, basePos.X, basePos.Z, basePos.Y, basePos.Y+0.20*scale, 0.014*scale, 0.011*scale, 10, true, true)

	if withCardinals {
		cardY := basePos.Y + 0.07*scale
		arm := 0.11 * scale
		mwstAddTube(steel, mwstV3(basePos.X-arm, cardY, basePos.Z), mwstV3(basePos.X+arm, cardY, basePos.Z), 0.004*scale, 0.004*scale, 6, true)
		mwstAddTube(steel, mwstV3(basePos.X, cardY, basePos.Z-arm), mwstV3(basePos.X, cardY, basePos.Z+arm), 0.004*scale, 0.004*scale, 6, true)
		// Small N marker sphere on +Z cardinal tip
		mwstAddSphere(accent, mwstV3(basePos.X, cardY, basePos.Z+arm), 0.010*scale, 6, 8)
	}

	vaneY := basePos.Y + 0.18*scale
	ctr := mwstV3(basePos.X, vaneY, basePos.Z)
	fwd := mwstRotY(mwstV3(1, 0, 0), headingRad).norm()
	right := mwstRotY(mwstV3(0, 0, 1), headingRad).norm()
	up := mwstV3(0, 1, 0)

	// Main horizontal arrow shaft
	pTail := ctr.add(fwd.scale(-0.20 * scale))
	pHead := ctr.add(fwd.scale(0.18 * scale))
	mwstAddTube(steel, pTail, pHead, 0.005*scale, 0.005*scale, 8, true)

	// Conical pointer arrowhead + counterweight collar
	mwstAddTube(accent, pHead, pHead.add(fwd.scale(0.065*scale)), 0.016*scale, 0.001*scale, 8, true)
	mwstAddSphere(accent, ctr.add(fwd.scale(0.09*scale)), 0.014*scale, 6, 8)

	// Trapezoidal vertical tail fin
	finCenter := ctr.add(fwd.scale(-0.15 * scale)).add(up.scale(0.018 * scale))
	mwstAddBoxBasis(accent, finCenter, fwd, up, right, 0.065*scale, 0.048*scale, 0.004*scale)
}

// ---------------------------------------------------------------------------
// Style 1: Classic Meteorological Stevenson-Screen Weather Station
// ---------------------------------------------------------------------------

func mwstBuildStevenson(bufs *mwstBuffers, rng *mwstRNG, headingRad float64, withBeacon bool) {
	// 1. Weathered concrete pad (y = 0 .. 0.10)
	padW, padD, padH := 2.04, 1.42, 0.10
	mwstAddBox(&bufs.concrete, mwstV3(0, padH*0.5, 0), padW*0.5, padH*0.5, padD*0.5, 0)
	// Chamfered concrete top step
	mwstAddBox(&bufs.concrete, mwstV3(0, padH+0.012, 0), padW*0.48, 0.012, padD*0.48, 0)
	padTop := padH + 0.024

	// 2. Stevenson Screen Louvered Wooden Instrument Box (x = -0.36, z = 0.0)
	sx, sz := -0.36, 0.0
	legTopY := 1.18
	boxW, boxD, boxH := 0.62, 0.56, 0.58
	boxY0 := legTopY
	boxY1 := boxY0 + boxH

	// 4 slightly splayed legs with metal foot brackets
	legBotOffX, legBotOffZ := 0.29, 0.26
	legTopOffX, legTopOffZ := 0.26, 0.23
	corners := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, c := range corners {
		p0 := mwstV3(sx+c[0]*legBotOffX, padTop, sz+c[1]*legBotOffZ)
		p1 := mwstV3(sx+c[0]*legTopOffX, legTopY, sz+c[1]*legTopOffZ)
		mwstAddTube(&bufs.housing, p0, p1, 0.028, 0.026, 8, true)
		// Steel anchor bracket & bolt
		mwstAddBox(&bufs.steel, mwstV3(p0.X, padTop+0.02, p0.Z), 0.042, 0.02, 0.042, 0)
	}

	// Horizontal tie rails & X-bracing on legs
	railY := 0.42
	for i := 0; i < 4; i++ {
		cA := corners[i]
		cB := corners[(i+1)%4]
		t := (railY - padTop) / (legTopY - padTop)
		ox := legBotOffX*(1-t) + legTopOffX*t
		oz := legBotOffZ*(1-t) + legTopOffZ*t
		pA := mwstV3(sx+cA[0]*ox, railY, sz+cA[1]*oz)
		pB := mwstV3(sx+cB[0]*ox, railY, sz+cB[1]*oz)
		mwstAddTube(&bufs.housing, pA, pB, 0.017, 0.017, 6, true)

		// Diagonal brace on each face
		pTopA := mwstV3(sx+cA[0]*legTopOffX, legTopY-0.06, sz+cA[1]*legTopOffZ)
		pBotB := mwstV3(sx+cB[0]*ox, railY+0.02, sz+cB[1]*oz)
		mwstAddTube(&bufs.housing, pTopA, pBotB, 0.013, 0.013, 6, true)
	}

	// Support floor deck under Stevenson screen
	mwstAddBox(&bufs.housing, mwstV3(sx, boxY0-0.02, sz), boxW*0.52, 0.022, boxD*0.52, 0)

	// Dark shadowed interior core behind louvers (uses solar/dark recess slot)
	mwstAddBox(&bufs.solar, mwstV3(sx, (boxY0+boxY1)*0.5, sz), boxW*0.39, boxH*0.44, boxD*0.39, 0)
	// Miniature internal thermometer & hygrometer cylinders inside recess
	mwstAddCylinder(&bufs.copper, sx-0.06, sz+0.12, boxY0+0.12, boxY0+0.42, 0.018, 0.018, 10, true, true)
	mwstAddCylinder(&bufs.steel, sx+0.07, sz+0.12, boxY0+0.14, boxY0+0.40, 0.022, 0.022, 10, true, true)

	// 4 vertical corner posts of the screen box
	for _, c := range corners {
		px := sx + c[0]*(boxW*0.5-0.026)
		pz := sz + c[1]*(boxD*0.5-0.026)
		mwstAddBox(&bufs.housing, mwstV3(px, (boxY0+boxY1)*0.5, pz), 0.028, boxH*0.5, 0.028, 0)
	}
	// Top and bottom perimeter frame rails
	for _, fy := range []float64{boxY0 + 0.025, boxY1 - 0.025} {
		mwstAddBox(&bufs.housing, mwstV3(sx, fy, sz+boxD*0.5-0.02), boxW*0.48, 0.024, 0.022, 0)
		mwstAddBox(&bufs.housing, mwstV3(sx, fy, sz-boxD*0.5+0.02), boxW*0.48, 0.024, 0.022, 0)
		mwstAddBox(&bufs.housing, mwstV3(sx+boxW*0.5-0.02, fy, sz), 0.022, 0.024, boxD*0.48, 0)
		mwstAddBox(&bufs.housing, mwstV3(sx-boxW*0.5+0.02, fy, sz), 0.022, 0.024, boxD*0.48, 0)
	}

	// Angled horizontal louver slats on all 4 sides (7 slats per face)
	numSlats := 7
	for k := 0; k < numSlats; k++ {
		sy := boxY0 + 0.07 + float64(k)*((boxH-0.14)/float64(numSlats-1))
		// Front (+Z) and Back (-Z) louvers
		mwstAddBoxTilted(&bufs.housing, mwstV3(sx, sy, sz+boxD*0.5-0.018), boxW*0.42, 0.008, 0.028, 0.42, 0)
		mwstAddBoxTilted(&bufs.housing, mwstV3(sx, sy, sz-boxD*0.5+0.018), boxW*0.42, 0.008, 0.028, -0.42, 0)
		// Right (+X) and Left (-X) louvers
		mwstAddBoxTilted(&bufs.housing, mwstV3(sx+boxW*0.5-0.018, sy, sz), boxD*0.42, 0.008, 0.028, 0.42, math.Pi*0.5)
		mwstAddBoxTilted(&bufs.housing, mwstV3(sx-boxW*0.5+0.018, sy, sz), boxD*0.42, 0.008, 0.028, -0.42, math.Pi*0.5)
	}

	// Front door brass hinges & latch handle
	mwstAddBox(&bufs.foil, mwstV3(sx-boxW*0.46, boxY0+0.14, sz+boxD*0.5+0.006), 0.018, 0.022, 0.008, 0)
	mwstAddBox(&bufs.foil, mwstV3(sx-boxW*0.46, boxY1-0.14, sz+boxD*0.5+0.006), 0.018, 0.022, 0.008, 0)
	mwstAddBox(&bufs.foil, mwstV3(sx+boxW*0.44, (boxY0+boxY1)*0.5, sz+boxD*0.5+0.012), 0.014, 0.036, 0.014, 0)

	// Ventilated overhanging double-pitched gable roof
	// Inner ceiling board + air gap spacers
	mwstAddBox(&bufs.housing, mwstV3(sx, boxY1+0.018, sz), boxW*0.52, 0.016, boxD*0.52, 0)
	for _, c := range corners {
		mwstAddBox(&bufs.housing, mwstV3(sx+c[0]*0.22, boxY1+0.048, sz+c[1]*0.20), 0.022, 0.022, 0.022, 0)
	}
	// Two sloped roof panels meeting at ridge along Z
	roofPitch := 0.24
	roofY := boxY1 + 0.11
	slopeHalfW := boxW * 0.34
	roofLenZ := boxD * 0.62
	mwstAddBoxBasis(&bufs.housing,
		mwstV3(sx-slopeHalfW*math.Cos(roofPitch)*0.94, roofY, sz),
		mwstV3(math.Cos(roofPitch), math.Sin(roofPitch), 0),
		mwstV3(-math.Sin(roofPitch), math.Cos(roofPitch), 0),
		mwstV3(0, 0, 1),
		slopeHalfW, 0.018, roofLenZ)
	mwstAddBoxBasis(&bufs.housing,
		mwstV3(sx+slopeHalfW*math.Cos(roofPitch)*0.94, roofY, sz),
		mwstV3(math.Cos(roofPitch), -math.Sin(roofPitch), 0),
		mwstV3(math.Sin(roofPitch), math.Cos(roofPitch), 0),
		mwstV3(0, 0, 1),
		slopeHalfW, 0.018, roofLenZ)
	// Ridge cap beam
	mwstAddBox(&bufs.housing, mwstV3(sx, roofY+slopeHalfW*math.Sin(roofPitch)+0.012, sz), 0.032, 0.018, roofLenZ+0.01, 0)

	// 3. Copper Rain-Gauge Cylinder (x = +0.58, z = +0.28)
	rx, rz := 0.58+rng.rangeF(-0.03, 0.03), 0.28+rng.rangeF(-0.03, 0.03)
	// Concrete collar base
	mwstAddCylinder(&bufs.concrete, rx, rz, padTop, padTop+0.05, 0.145, 0.135, 16, true, true)
	// Main copper rain gauge cylinder body
	gaugeY0 := padTop + 0.05
	gaugeY1 := gaugeY0 + 0.54
	mwstAddCylinder(&bufs.copper, rx, rz, gaugeY0, gaugeY1, 0.105, 0.105, 20, true, false)
	// Rolled brass collector rim + beveled funnel top
	mwstAddLathe(&bufs.foil, rx, rz, [][2]float64{
		{0.105, gaugeY1 - 0.02},
		{0.116, gaugeY1},
		{0.116, gaugeY1 + 0.032},
		{0.102, gaugeY1 + 0.036},
		{0.022, gaugeY1 - 0.06},
	}, 20)
	// Side graduated measuring sight tube & 3 base clips
	mwstAddTube(&bufs.steel, mwstV3(rx+0.118, gaugeY0+0.08, rz), mwstV3(rx+0.118, gaugeY1-0.08, rz), 0.008, 0.008, 8, true)
	for k := 0; k < 3; k++ {
		a := float64(k) * (2 * math.Pi / 3.0)
		mwstAddBox(&bufs.steel, mwstV3(rx+0.112*math.Cos(a), gaugeY0+0.02, rz+0.112*math.Sin(a)), 0.016, 0.028, 0.016, -a)
	}

	// 4. Galvanized Steel Mast with 3-Cup Anemometer & Wind Vane (x = +0.48, z = -0.26)
	mx, mz := 0.48, -0.26
	mastTopY := 2.98
	// Steel base flange & 4 bolts
	mwstAddCylinder(&bufs.steel, mx, mz, padTop, padTop+0.025, 0.12, 0.11, 14, true, true)
	for k := 0; k < 4; k++ {
		a := float64(k)*math.Pi*0.5 + math.Pi*0.25
		mwstAddCylinder(&bufs.steel, mx+0.085*math.Cos(a), mz+0.085*math.Sin(a), padTop+0.025, padTop+0.045, 0.011, 0.011, 6, true, true)
	}
	// Stepped mast pole
	mwstAddCylinder(&bufs.steel, mx, mz, padTop+0.025, 1.55, 0.034, 0.030, 14, false, true)
	mwstAddCylinder(&bufs.steel, mx, mz, 1.55, mastTopY, 0.026, 0.020, 14, false, true)

	// Mid-height white data-logger junction box on mast
	mwstAddBox(&bufs.housing, mwstV3(mx-0.09, 1.38, mz), 0.08, 0.11, 0.065, 0)
	mwstAddBox(&bufs.steel, mwstV3(mx-0.03, 1.38, mz), 0.03, 0.03, 0.04, 0)
	if withBeacon {
		mwstAddSphere(&bufs.beacon, mwstV3(mx-0.172, 1.44, mz+0.03), 0.011, 8, 10)
	}

	// Horizontal sensor crossarm near mast top (y = 2.66)
	armY := 2.66
	armSpan := 0.42
	mwstAddTube(&bufs.steel, mwstV3(mx-armSpan, armY, mz), mwstV3(mx+armSpan, armY, mz), 0.014, 0.014, 10, true)
	mwstAddCylinder(&bufs.steel, mx, mz, armY-0.035, armY+0.035, 0.034, 0.034, 10, true, true)

	// 3-cup anemometer on left end of crossarm
	spinPhase := rng.rangeF(0, 2*math.Pi)
	mwstAddAnemometer(&bufs.steel, &bufs.copper, mwstV3(mx-armSpan, armY, mz), 1.0, spinPhase)

	// Secondary small temperature probe on right end of crossarm
	mwstAddCylinder(&bufs.housing, mx+armSpan, mz, armY-0.11, armY+0.02, 0.036, 0.036, 12, true, true)

	// Directional wind vane at mast apex
	mwstAddWindVane(&bufs.steel, &bufs.copper, mwstV3(mx, mastTopY, mz), 1.15, headingRad, true)
}

// ---------------------------------------------------------------------------
// Style 2: Alpine Solar Telemetry Tripod
// ---------------------------------------------------------------------------

func mwstBuildAlpine(bufs *mwstBuffers, rng *mwstRNG, headingRad float64, withBeacon bool) {
	// 1. Anchored Aluminum Tripod (3 legs 120 deg apart)
	footR := 0.80
	hubY := 1.48
	spreaderY := 0.68
	mastTopY := 2.86

	for k := 0; k < 3; k++ {
		ang := float64(k)*(2*math.Pi/3.0) + math.Pi/6.0
		fx := footR * math.Cos(ang)
		fz := footR * math.Sin(ang)

		// Anchored rock/ice footplate & 3 piton bolts
		mwstAddCylinder(&bufs.concrete, fx, fz, 0.0, 0.045, 0.105, 0.088, 12, true, true)
		for b := 0; b < 3; b++ {
			ba := ang + float64(b)*(2*math.Pi/3.0)
			mwstAddCylinder(&bufs.steel, fx+0.068*math.Cos(ba), fz+0.068*math.Sin(ba), 0.045, 0.072, 0.010, 0.010, 6, true, true)
		}

		// Main tubular aluminum tripod leg from footplate to central hub
		pFoot := mwstV3(fx, 0.045, fz)
		pHub := mwstV3(0.055*math.Cos(ang), hubY, 0.055*math.Sin(ang))
		mwstAddTube(&bufs.steel, pFoot, pHub, 0.026, 0.023, 10, true)

		// Mid-height spreader strut from leg to center mast collar
		t := (spreaderY - 0.045) / (hubY - 0.045)
		pMid := pFoot.add(pHub.sub(pFoot).scale(t))
		mwstAddTube(&bufs.steel, pMid, mwstV3(0, spreaderY, 0), 0.016, 0.016, 8, true)

		// Perimeter triangular tie-bar between adjacent tripod legs
		nextAng := float64((k+1)%3)*(2*math.Pi/3.0) + math.Pi/6.0
		pFootNext := mwstV3(footR*math.Cos(nextAng), 0.045, footR*math.Sin(nextAng))
		pHubNext := mwstV3(0.055*math.Cos(nextAng), hubY, 0.055*math.Sin(nextAng))
		pMidNext := pFootNext.add(pHubNext.sub(pFootNext).scale(t))
		mwstAddTube(&bufs.steel, pMid, pMidNext, 0.012, 0.012, 8, true)
	}

	// Central ground stake + telescoping vertical mast + hub collars
	mwstAddCylinder(&bufs.concrete, 0, 0, 0.0, 0.06, 0.085, 0.075, 12, true, true)
	mwstAddCylinder(&bufs.steel, 0, 0, 0.06, hubY+0.10, 0.036, 0.034, 14, false, true)
	mwstAddCylinder(&bufs.steel, 0, 0, hubY+0.10, mastTopY, 0.028, 0.022, 14, false, true)
	// Machined hub & spreader clamp collars
	mwstAddCylinder(&bufs.concrete, 0, 0, spreaderY-0.04, spreaderY+0.04, 0.058, 0.058, 12, true, true)
	mwstAddCylinder(&bufs.concrete, 0, 0, hubY-0.06, hubY+0.06, 0.074, 0.068, 14, true, true)

	// 2. Sealed Telemetry Battery & Datalogger Box (mounted at y = 0.88 .. 1.32)
	boxCenter := mwstV3(0, 1.10, -0.19)
	mwstAddBox(&bufs.housing, boxCenter, 0.19, 0.22, 0.14, 0)
	// Recessed gasket lid & 2 heavy steel latches
	mwstAddBox(&bufs.housing, mwstV3(0, 1.10, -0.338), 0.18, 0.21, 0.014, 0)
	mwstAddBox(&bufs.steel, mwstV3(0.195, 1.18, -0.27), 0.014, 0.032, 0.022, 0)
	mwstAddBox(&bufs.steel, mwstV3(0.195, 1.02, -0.27), 0.014, 0.032, 0.022, 0)
	// Gold thermal foil insulation band around lower battery compartment
	mwstAddBox(&bufs.foil, mwstV3(0, 0.96, -0.19), 0.196, 0.055, 0.146, 0)
	// Mounting U-clamps & weatherproof cable conduit to mast
	mwstAddBox(&bufs.steel, mwstV3(0, 1.24, -0.04), 0.055, 0.022, 0.05, 0)
	mwstAddBox(&bufs.steel, mwstV3(0, 0.96, -0.04), 0.055, 0.022, 0.05, 0)
	mwstAddTube(&bufs.concrete, mwstV3(0.08, 1.32, -0.18), mwstV3(0.03, 1.44, -0.02), 0.012, 0.012, 8, true)
	if withBeacon {
		mwstAddSphere(&bufs.beacon, mwstV3(-0.12, 1.25, -0.352), 0.013, 8, 10)
	}

	// 3. Tilted Photovoltaic Solar Panel (y = 1.68 .. 2.18, facing +Z)
	panelPitch := 0.66 + rng.rangeF(-0.06, 0.06) // ~38 deg alpine tilt
	panelCtr := mwstV3(0, 1.88, 0.28)
	// Articulated steel support strut & pivot yoke
	mwstAddTube(&bufs.steel, mwstV3(0, 1.72, 0.02), mwstV3(0, 1.84, 0.22), 0.016, 0.016, 8, true)
	mwstAddTube(&bufs.steel, mwstV3(0, 1.98, 0.02), mwstV3(0, 1.92, 0.22), 0.014, 0.014, 8, true)

	// Aluminum solar frame backing
	panelW, panelH := 0.66, 0.44
	mwstAddBoxTilted(&bufs.steel, panelCtr, panelW*0.5, panelH*0.5, 0.016, -panelPitch, 0)
	// Dark photovoltaic blue cell face slightly proud of frame
	faceNorm := mwstRotX(mwstV3(0, 0, 1), -panelPitch)
	cellCtr := panelCtr.add(faceNorm.scale(0.012))
	mwstAddBoxTilted(&bufs.solar, cellCtr, panelW*0.465, panelH*0.46, 0.008, -panelPitch, 0)
	// Subtle silver cell busbar grid dividers
	for _, gx := range []float64{-0.15, 0.0, 0.15} {
		divPos := cellCtr.add(mwstV3(gx, 0, 0)).add(faceNorm.scale(0.006))
		mwstAddBoxTilted(&bufs.steel, divPos, 0.004, panelH*0.455, 0.003, -panelPitch, 0)
	}
	for _, gy := range []float64{-0.09, 0.09} {
		off := mwstRotX(mwstV3(0, gy, 0), -panelPitch)
		divPos := cellCtr.add(off).add(faceNorm.scale(0.006))
		mwstAddBoxTilted(&bufs.steel, divPos, panelW*0.46, 0.004, 0.003, -panelPitch, 0)
	}

	// 4. Multi-Plate Radiation Shield Stack (side boom at y = 2.26, x = -0.34)
	radX, radY := -0.34, 2.26
	mwstAddTube(&bufs.steel, mwstV3(0, radY, 0), mwstV3(radX, radY, 0), 0.013, 0.012, 8, true)
	mwstAddCylinder(&bufs.steel, radX, 0, radY-0.20, radY+0.03, 0.022, 0.022, 10, true, true)
	// 7 stacked white gill plates
	for p := 0; p < 7; p++ {
		py := radY - 0.19 + float64(p)*0.034
		mwstAddLathe(&bufs.housing, radX, 0, [][2]float64{
			{0.088, py},
			{0.080, py + 0.014},
			{0.026, py + 0.018},
		}, 16)
	}
	// Top domed cap plate
	mwstAddCylinder(&bufs.housing, radX, 0, radY+0.032, radY+0.052, 0.086, 0.072, 16, true, true)

	// 5. Top Anemometer & Wind-Vane Crossarm (y = 2.66)
	armY := 2.66
	armHalf := 0.44
	mwstAddTube(&bufs.steel, mwstV3(-armHalf, armY, 0), mwstV3(armHalf, armY, 0), 0.015, 0.015, 10, true)
	mwstAddCylinder(&bufs.concrete, 0, 0, armY-0.035, armY+0.035, 0.036, 0.036, 10, true, true)

	spinPhase := rng.rangeF(0, 2*math.Pi)
	mwstAddAnemometer(&bufs.steel, &bufs.housing, mwstV3(-armHalf, armY, 0), 1.0, spinPhase)
	mwstAddWindVane(&bufs.steel, &bufs.housing, mwstV3(armHalf, armY, 0), 1.05, headingRad, false)

	// Miniature pyranometer dome sensor on forward stub
	mwstAddTube(&bufs.steel, mwstV3(0, armY, 0), mwstV3(0, armY, 0.18), 0.010, 0.010, 8, true)
	mwstAddCylinder(&bufs.housing, 0, 0.18, armY-0.01, armY+0.035, 0.038, 0.034, 12, true, true)
	mwstAddSphere(&bufs.solar, mwstV3(0, armY+0.035, 0.18), 0.024, 6, 10)

	// 6. Satellite Uplink Whip Antenna & Ground-Plane Radials (y = 2.86 .. 3.38)
	mwstAddCylinder(&bufs.concrete, 0, 0, mastTopY, mastTopY+0.07, 0.028, 0.022, 12, true, true)
	mwstAddCylinder(&bufs.steel, 0, 0, mastTopY+0.07, mastTopY+0.50, 0.008, 0.0035, 8, false, true)
	mwstAddSphere(&bufs.housing, mwstV3(0, mastTopY+0.505, 0), 0.011, 6, 8)
	for r := 0; r < 4; r++ {
		ra := float64(r)*math.Pi*0.5 + math.Pi*0.25
		p0 := mwstV3(0, mastTopY+0.05, 0)
		p1 := mwstV3(0.22*math.Cos(ra), mastTopY-0.06, 0.22*math.Sin(ra))
		mwstAddTube(&bufs.steel, p0, p1, 0.004, 0.003, 6, true)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Sci-Fi Planetary Atmosphere Probe Mast
// ---------------------------------------------------------------------------

func mwstBuildPlanetary(bufs *mwstBuffers, rng *mwstRNG, headingRad float64, withBeacon bool) {
	// 1. 3 Splayed Hydraulic Landing Legs (120 deg apart)
	footR := 0.88
	chassisY := 0.78
	coreTopY := 1.54

	for k := 0; k < 3; k++ {
		ang := float64(k) * (2 * math.Pi / 3.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		fx, fz := footR*ca, footR*sa

		// Hexagonal shock-absorbing landing footpad resting cleanly on y = 0
		mwstAddCylinder(&bufs.concrete, fx, fz, 0.0, 0.055, 0.155, 0.125, 6, true, true)
		mwstAddCylinder(&bufs.steel, fx, fz, 0.055, 0.095, 0.065, 0.052, 8, true, true)

		// Hydraulic outer cylinder (upper half) + gleaming chrome piston rod (lower half)
		pFoot := mwstV3(fx, 0.09, fz)
		pChassis := mwstV3(0.28*ca, chassisY+0.12, 0.28*sa)
		pMid := pFoot.add(pChassis.sub(pFoot).scale(0.48))
		mwstAddTube(&bufs.steel, pFoot, pMid, 0.024, 0.024, 10, true)
		mwstAddTube(&bufs.concrete, pMid, pChassis, 0.040, 0.044, 10, true)

		// Lower diagonal stabilizer damper strut
		pLowerAttach := mwstV3(0.22*ca, chassisY-0.06, 0.22*sa)
		pKnee := pFoot.add(pChassis.sub(pFoot).scale(0.32))
		mwstAddTube(&bufs.steel, pKnee, pLowerAttach, 0.017, 0.017, 8, true)

		// Gold-foil thermal boot collar at leg-chassis joint
		mwstAddSphere(&bufs.foil, pChassis, 0.055, 8, 10)
	}

	// 2. Gold-Foil Insulated Sensor Core (y = 0.72 .. 1.54)
	// Lower & upper octagonal titanium chassis rings
	mwstAddCylinder(&bufs.concrete, 0, 0, chassisY-0.08, chassisY+0.04, 0.34, 0.36, 8, true, true)
	mwstAddCylinder(&bufs.concrete, 0, 0, coreTopY-0.04, coreTopY+0.06, 0.34, 0.28, 8, true, true)

	// Main gold Kapton foil core drum (octagonal with subtle seeded facet bands)
	foilJitter := rng.rangeF(-0.008, 0.008)
	mwstAddLathe(&bufs.foil, 0, 0, [][2]float64{
		{0.31, chassisY + 0.04},
		{0.325 + foilJitter, chassisY + 0.24},
		{0.315 - foilJitter, chassisY + 0.44},
		{0.328 + foilJitter, chassisY + 0.62},
		{0.30, coreTopY - 0.04},
	}, 8)

	// 4 vertical ceramic-titanium armor ribs framing the gold-foil core
	for r := 0; r < 4; r++ {
		ra := float64(r)*math.Pi*0.5 + math.Pi*0.25
		rx, rz := 0.33*math.Cos(ra), 0.33*math.Sin(ra)
		mwstAddBox(&bufs.housing, mwstV3(rx, (chassisY+coreTopY)*0.5, rz), 0.042, 0.36, 0.036, -ra)
	}

	// Atmospheric intake transducer port on core side
	mwstAddCylinder(&bufs.steel, 0.36, 0, 1.05, 1.25, 0.045, 0.038, 12, true, true)
	mwstAddTube(&bufs.copper, mwstV3(0.30, 0.90, 0.14), mwstV3(0.30, 1.44, 0.14), 0.014, 0.014, 8, true)

	// 3. 3 Radial Radiation Collector Fins (offset 60 deg from legs)
	for k := 0; k < 3; k++ {
		ang := float64(k)*(2*math.Pi/3.0) + math.Pi/3.0
		dir := mwstV3(math.Cos(ang), 0, math.Sin(ang))
		side := mwstV3(-math.Sin(ang), 0, math.Cos(ang))
		up := mwstV3(0, 1, 0)

		// Angled collector wing fin
		finCtr := dir.scale(0.62).add(mwstV3(0, 1.24, 0))
		finDir := dir.scale(0.94).add(up.scale(0.34)).norm()
		finUp := side.cross(finDir).norm()
		// Steel perimeter frame
		mwstAddBoxBasis(&bufs.steel, finCtr, finDir, finUp, side, 0.28, 0.014, 0.16)
		// Dark photovoltaic / radiation collector face (top & bottom)
		mwstAddBoxBasis(&bufs.solar, finCtr.add(finUp.scale(0.010)), finDir, finUp, side, 0.255, 0.008, 0.14)
		// Support root strut from chassis
		mwstAddTube(&bufs.steel, dir.scale(0.32).add(mwstV3(0, 1.02, 0)), dir.scale(0.54).add(mwstV3(0, 1.18, 0)), 0.016, 0.014, 8, true)
	}

	// 4. Telescoping Probe Mast (y = 1.60 .. 3.04)
	mastTopY := 3.04
	mwstAddCylinder(&bufs.housing, 0, 0, coreTopY+0.06, 2.28, 0.072, 0.056, 12, false, true)
	mwstAddCylinder(&bufs.steel, 0, 0, 2.28, mastTopY, 0.044, 0.036, 12, false, true)
	// Mast rib collars
	for _, cy := range []float64{1.92, 2.26, 2.88} {
		mwstAddCylinder(&bufs.concrete, 0, 0, cy-0.025, cy+0.025, 0.082, 0.082, 12, true, true)
	}

	// Directional Spectrometer / Atmospheric Turret Head (rotated by headingRad)
	turretY := 2.08
	turretDir := mwstRotY(mwstV3(1, 0, 0), headingRad).norm()
	turretRight := mwstRotY(mwstV3(0, 0, 1), headingRad).norm()
	turretUp := mwstV3(0, 1, 0)
	mwstAddBoxBasis(&bufs.housing, turretDir.scale(0.11).add(mwstV3(0, turretY, 0)), turretDir, turretUp, turretRight, 0.11, 0.075, 0.095)
	// Recessed sensor lens barrel pointing along heading
	lensP0 := turretDir.scale(0.20).add(mwstV3(0, turretY, 0))
	lensP1 := turretDir.scale(0.27).add(mwstV3(0, turretY, 0))
	mwstAddTube(&bufs.concrete, lensP0, lensP1, 0.044, 0.048, 12, true)
	mwstAddSphere(&bufs.solar, lensP1, 0.032, 8, 10)

	// 5. 3D Ultrasonic Wind Array (y = 2.46 .. 2.82)
	sonicY0, sonicY1 := 2.46, 2.82
	mwstAddCylinder(&bufs.housing, 0, 0, sonicY0-0.018, sonicY0+0.018, 0.145, 0.145, 16, true, true)
	mwstAddCylinder(&bufs.housing, 0, 0, sonicY1-0.018, sonicY1+0.018, 0.145, 0.145, 16, true, true)
	for p := 0; p < 4; p++ {
		pa := float64(p)*math.Pi*0.5 + headingRad
		px, pz := 0.122*math.Cos(pa), 0.122*math.Sin(pa)
		mwstAddTube(&bufs.steel, mwstV3(px, sonicY0, pz), mwstV3(px, sonicY1, pz), 0.010, 0.010, 8, true)
		// Opposing angled acoustic transducer pods
		pBotPod := mwstV3(0.088*math.Cos(pa), sonicY0+0.07, 0.088*math.Sin(pa))
		pTopPod := mwstV3(0.088*math.Cos(pa), sonicY1-0.07, 0.088*math.Sin(pa))
		mwstAddTube(&bufs.copper, mwstV3(px, sonicY0+0.04, pz), pBotPod, 0.012, 0.009, 8, true)
		mwstAddTube(&bufs.copper, mwstV3(px, sonicY1-0.04, pz), pTopPod, 0.012, 0.009, 8, true)
	}

	// 6. Glowing Status Beacon Crown & Protective Cage (y = 3.04 .. 3.40)
	mwstAddCylinder(&bufs.concrete, 0, 0, mastTopY, mastTopY+0.06, 0.088, 0.076, 12, true, true)
	if withBeacon {
		// Glowing emissive beacon core dome
		mwstAddCylinder(&bufs.beacon, 0, 0, mastTopY+0.06, mastTopY+0.20, 0.056, 0.052, 14, true, false)
		mwstAddSphere(&bufs.beacon, mwstV3(0, mastTopY+0.20, 0), 0.052, 10, 14)
		// Secondary status indicator LEDs around core upper collar
		for k := 0; k < 4; k++ {
			la := float64(k) * math.Pi * 0.5
			mwstAddSphere(&bufs.beacon, mwstV3(0.325*math.Cos(la), coreTopY+0.01, 0.325*math.Sin(la)), 0.016, 6, 8)
		}
	} else {
		mwstAddCylinder(&bufs.solar, 0, 0, mastTopY+0.06, mastTopY+0.20, 0.056, 0.052, 14, true, false)
		mwstAddSphere(&bufs.solar, mwstV3(0, mastTopY+0.20, 0), 0.052, 10, 14)
	}
	// 4 protective titanium guard bars around beacon + top antenna spire
	for k := 0; k < 4; k++ {
		ga := float64(k)*math.Pi*0.5 + math.Pi*0.25
		p0 := mwstV3(0.074*math.Cos(ga), mastTopY+0.05, 0.074*math.Sin(ga))
		p1 := mwstV3(0.074*math.Cos(ga), mastTopY+0.24, 0.074*math.Sin(ga))
		p2 := mwstV3(0.020*math.Cos(ga), mastTopY+0.29, 0.020*math.Sin(ga))
		mwstAddTube(&bufs.steel, p0, p1, 0.007, 0.007, 6, true)
		mwstAddTube(&bufs.steel, p1, p2, 0.007, 0.006, 6, true)
	}
	mwstAddCylinder(&bufs.steel, 0, 0, mastTopY+0.28, mastTopY+0.36, 0.024, 0.006, 10, true, true)
}
