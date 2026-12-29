package meshwe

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mwvnPresetRooster    = "rooster"
	mwvnPresetDragon     = "dragon"
	mwvnPresetShip       = "ship"
	mwvnPresetAnemometer = "anemometer"
	mwvnPresetCupola     = "cupola"
	mwvnPresetWitch      = "witch"

	mwvnFinishCopper    = "copper"
	mwvnFinishVerdigris = "verdigris"
	mwvnFinishIron      = "iron"
	mwvnFinishBrass     = "brass"
	mwvnFinishSteel     = "steel"

	mwvnDefaultPreset    = mwvnPresetRooster
	mwvnDefaultScale     = 1.0
	mwvnDefaultHeading   = 0.0
	mwvnDefaultCardinals = true
	mwvnDefaultSeed      = int64(1)

	mwvnMinScale = 0.05
	mwvnMaxScale = 50.0
)

var MeshweathervaneCommand = &clikit.Command{
	Name:    "meshweathervane",
	Summary: "Generate procedural rooftop weathervane, anemometer, and barn cupola GLBs (rooster, dragon, ship, anemometer, cupola, witch)",
	Define:  mwvnDefine,
}

type mwvnOptions struct {
	Preset    string
	Scale     float64
	Heading   float64
	Cardinals bool
	Finish    string
	Seed      int64
}

type mwvnReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Heading   float64    `json:"heading"`
	Cardinals bool       `json:"cardinals"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials int        `json:"materials"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwvnResult struct {
	clikit.Result
	mwvnReport
}

func mwvnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		preset    string
		scale     float64
		heading   float64
		cardinals bool
		finish    string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwvnDefaultPreset, "weathervane `style`: rooster, dragon, ship, anemometer, cupola, or witch")
	fs.Float64Var(&scale, "scale", mwvnDefaultScale, "uniform scale `factor` (0.05..50)")
	fs.Float64Var(&heading, "heading", mwvnDefaultHeading, "wind pointer azimuth in `degrees` (0..360)")
	fs.BoolVar(&cardinals, "cardinals", mwvnDefaultCardinals, "include N/E/S/W compass crossbars")
	fs.StringVar(&finish, "finish", "", "metal `finish`: copper, verdigris, iron, brass, or steel (style default if omitted)")
	fs.Int64Var(&seed, "seed", mwvnDefaultSeed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh weathervane takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh weathervane needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mwvnValidPreset(preset) {
			return clikit.Usagef("-style must be rooster, dragon, ship, anemometer, cupola, or witch, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mwvnMinScale || scale > mwvnMaxScale {
			return clikit.Usagef("-scale must be in [%.2f, %.1f], got %v", mwvnMinScale, mwvnMaxScale, scale)
		}
		if math.IsNaN(heading) || math.IsInf(heading, 0) || heading < 0 || heading > 360 {
			return clikit.Usagef("-heading must be in [0, 360], got %v", heading)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mwvnValidFinish(finish) {
			return clikit.Usagef("-finish must be copper, verdigris, iron, brass, or steel, got %q", finish)
		}

		opts := mwvnOptions{
			Preset:    preset,
			Scale:     scale,
			Heading:   heading,
			Cardinals: cardinals,
			Finish:    finish,
			Seed:      seed,
		}

		rep, err := mwvnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwvnResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshweathervane"},
			mwvnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, heading=%.1fdeg, cardinals=%t, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Heading, rep.Cardinals, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwvnValidPreset(p string) bool {
	switch p {
	case mwvnPresetRooster, mwvnPresetDragon, mwvnPresetShip, mwvnPresetAnemometer, mwvnPresetCupola, mwvnPresetWitch:
		return true
	default:
		return false
	}
}

func mwvnValidFinish(f string) bool {
	switch f {
	case mwvnFinishCopper, mwvnFinishVerdigris, mwvnFinishIron, mwvnFinishBrass, mwvnFinishSteel:
		return true
	default:
		return false
	}
}

func mwvnDefaultFinishForPreset(p string) string {
	switch p {
	case mwvnPresetDragon, mwvnPresetWitch:
		return mwvnFinishIron
	case mwvnPresetAnemometer:
		return mwvnFinishSteel
	case mwvnPresetShip:
		return mwvnFinishVerdigris
	default:
		return mwvnFinishCopper
	}
}

// ---------------------------------------------------------------------------
// Deterministic RNG
// ---------------------------------------------------------------------------

type mwvnRNG struct {
	state uint64
}

func mwvnNewRNG(seed int64) *mwvnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mwvnRNG{state: s}
}

func (r *mwvnRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwvnRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mwvnRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// ---------------------------------------------------------------------------
// Submesh & Material Palette
// ---------------------------------------------------------------------------

type mwvnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mwvnBuffers struct {
	primary mwvnSubmesh // mast, spire, arrow shaft, main silhouette crest
	accent  mwvnSubmesh // gilded N/E/S/W arms & letters, orbs, sails, wind cups, moon
	mount   mwvnSubmesh // roof ridge saddle, tripod legs, or cupola painted timber
	roof    mwvnSubmesh // cupola copper bell roof, dark louver recess, or sensor trim
}

type mwvnMatSpec struct {
	name      string
	color     [3]float32
	roughness float32
	metallic  float32
}

func mwvnSRGBToLinear(r, g, b float64) [3]float32 {
	conv := func(c float64) float32 {
		if c <= 0.04045 {
			return float32(c / 12.92)
		}
		return float32(math.Pow((c+0.055)/1.055, 2.4))
	}
	return [3]float32{conv(r), conv(g), conv(b)}
}

func mwvnPalette(preset, finish string) [4]mwvnMatSpec {
	var primary mwvnMatSpec
	switch finish {
	case mwvnFinishCopper:
		primary = mwvnMatSpec{name: "weathervane_copper", color: mwvnSRGBToLinear(0.74, 0.43, 0.27), roughness: 0.28, metallic: 0.88}
	case mwvnFinishVerdigris:
		primary = mwvnMatSpec{name: "weathervane_verdigris", color: mwvnSRGBToLinear(0.32, 0.56, 0.49), roughness: 0.62, metallic: 0.34}
	case mwvnFinishIron:
		primary = mwvnMatSpec{name: "weathervane_iron", color: mwvnSRGBToLinear(0.18, 0.19, 0.21), roughness: 0.54, metallic: 0.78}
	case mwvnFinishBrass:
		primary = mwvnMatSpec{name: "weathervane_brass", color: mwvnSRGBToLinear(0.80, 0.64, 0.27), roughness: 0.24, metallic: 0.90}
	case mwvnFinishSteel:
		primary = mwvnMatSpec{name: "weathervane_steel", color: mwvnSRGBToLinear(0.72, 0.75, 0.78), roughness: 0.26, metallic: 0.86}
	default:
		primary = mwvnMatSpec{name: "weathervane_copper", color: mwvnSRGBToLinear(0.74, 0.43, 0.27), roughness: 0.28, metallic: 0.88}
	}

	accent := mwvnMatSpec{name: "weathervane_gilded", color: mwvnSRGBToLinear(0.85, 0.69, 0.30), roughness: 0.24, metallic: 0.90}
	if finish == mwvnFinishBrass {
		accent = mwvnMatSpec{name: "weathervane_bronze", color: mwvnSRGBToLinear(0.55, 0.36, 0.20), roughness: 0.34, metallic: 0.84}
	} else if preset == mwvnPresetAnemometer {
		accent = mwvnMatSpec{name: "weathervane_cup_orange", color: mwvnSRGBToLinear(0.86, 0.32, 0.14), roughness: 0.36, metallic: 0.18}
	} else if preset == mwvnPresetWitch {
		accent = mwvnMatSpec{name: "weathervane_moon_brass", color: mwvnSRGBToLinear(0.86, 0.74, 0.38), roughness: 0.30, metallic: 0.86}
	}

	mount := mwvnMatSpec{name: "weathervane_mount_iron", color: mwvnSRGBToLinear(0.22, 0.23, 0.25), roughness: 0.60, metallic: 0.72}
	roof := mwvnMatSpec{name: "weathervane_roof_trim", color: mwvnSRGBToLinear(0.30, 0.27, 0.24), roughness: 0.68, metallic: 0.15}

	switch preset {
	case mwvnPresetCupola:
		mount = mwvnMatSpec{name: "cupola_wood_white", color: mwvnSRGBToLinear(0.92, 0.90, 0.86), roughness: 0.58, metallic: 0.02}
		if finish == mwvnFinishVerdigris {
			roof = mwvnMatSpec{name: "cupola_roof_verdigris", color: mwvnSRGBToLinear(0.30, 0.54, 0.47), roughness: 0.56, metallic: 0.38}
		} else {
			roof = mwvnMatSpec{name: "cupola_roof_copper", color: mwvnSRGBToLinear(0.68, 0.38, 0.24), roughness: 0.32, metallic: 0.84}
		}
	case mwvnPresetAnemometer:
		mount = mwvnMatSpec{name: "anemometer_tripod", color: mwvnSRGBToLinear(0.32, 0.35, 0.38), roughness: 0.42, metallic: 0.78}
		roof = mwvnMatSpec{name: "anemometer_housing", color: mwvnSRGBToLinear(0.90, 0.91, 0.92), roughness: 0.40, metallic: 0.08}
	}

	return [4]mwvnMatSpec{primary, accent, mount, roof}
}

// ---------------------------------------------------------------------------
// Build & Export Pipeline
// ---------------------------------------------------------------------------

func mwvnBuild(opts mwvnOptions) (*scenemodel.Built, mwvnReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mwvnDefaultPreset
	}
	if !mwvnValidPreset(preset) {
		return nil, mwvnReport{}, fmt.Errorf("gen mesh weathervane: unsupported style %q", opts.Preset)
	}
	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mwvnDefaultFinishForPreset(preset)
	}
	if !mwvnValidFinish(finish) {
		return nil, mwvnReport{}, fmt.Errorf("gen mesh weathervane: unsupported finish %q", opts.Finish)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale < mwvnMinScale || opts.Scale > mwvnMaxScale {
		return nil, mwvnReport{}, fmt.Errorf("gen mesh weathervane: scale must be in [%.2f, %.1f], got %v", mwvnMinScale, mwvnMaxScale, opts.Scale)
	}
	if math.IsNaN(opts.Heading) || math.IsInf(opts.Heading, 0) || opts.Heading < 0 || opts.Heading > 360 {
		return nil, mwvnReport{}, fmt.Errorf("gen mesh weathervane: heading must be in [0, 360], got %v", opts.Heading)
	}

	rng := mwvnNewRNG(opts.Seed)
	bufs := &mwvnBuffers{}
	headingRad := opts.Heading * math.Pi / 180.0

	switch preset {
	case mwvnPresetRooster:
		mwvnBuildRooster(bufs, rng, headingRad, opts.Cardinals)
	case mwvnPresetDragon:
		mwvnBuildDragon(bufs, rng, headingRad, opts.Cardinals)
	case mwvnPresetShip:
		mwvnBuildShip(bufs, rng, headingRad, opts.Cardinals)
	case mwvnPresetAnemometer:
		mwvnBuildAnemometer(bufs, rng, headingRad, opts.Cardinals)
	case mwvnPresetCupola:
		mwvnBuildCupola(bufs, rng, headingRad, opts.Cardinals)
	case mwvnPresetWitch:
		mwvnBuildWitch(bufs, rng, headingRad, opts.Cardinals)
	}

	// Ground cleanly at y = 0 and apply uniform scale.
	allBufs := []*mwvnSubmesh{&bufs.primary, &bufs.accent, &bufs.mount, &bufs.roof}
	minY := math.Inf(1)
	for _, b := range allBufs {
		for _, v := range b.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	scale32 := float32(opts.Scale)
	shiftY := float32(-minY)
	for _, b := range allBufs {
		for i := range b.positions {
			b.positions[i].X *= scale32
			b.positions[i].Y = (b.positions[i].Y + shiftY) * scale32
			b.positions[i].Z *= scale32
		}
	}

	palette := mwvnPalette(preset, finish)
	parts := make([]scenemodel.Part, 0, len(allBufs))
	for i, b := range allBufs {
		if len(b.positions) == 0 || len(b.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		spec := palette[i]
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: b.positions,
				Normals:   b.normals,
				UVs:       b.uvs,
				Indices:   authorwinding.FaceOutward(b.positions, b.normals, b.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name:        spec.name,
				DoubleSided: spec.name == "weathervane_copper" || spec.name == "weathervane_iron" || spec.name == "weathervane_moon_brass", // seen from both sides
				BaseColor:   math3d.Vec4{X: spec.color[0], Y: spec.color[1], Z: spec.color[2], W: 1.0},
				Roughness:   spec.roughness,
				Metallic:    spec.metallic,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("weathervane")
	if err := root.AddChild(node); err != nil {
		return nil, mwvnReport{}, fmt.Errorf("gen mesh weathervane: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"weathervane": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "weathervane",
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

	rep := mwvnReport{
		Preset:    preset,
		Finish:    finish,
		Scale:     opts.Scale,
		Heading:   opts.Heading,
		Cardinals: opts.Cardinals,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: len(parts),
		Submeshes: len(parts),
		BoundsMin: mwvnCleanVec3(bMin),
		BoundsMax: mwvnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwvnWriteGLB(outPath string, opts mwvnOptions) (mwvnReport, error) {
	built, rep, err := mwvnBuild(opts)
	if err != nil {
		return mwvnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwvnReport{}, fmt.Errorf("gen mesh weathervane: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwvnReport{}, fmt.Errorf("gen mesh weathervane: mkdir: %w", err)
	}
	if err := mwvnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwvnReport{}, fmt.Errorf("gen mesh weathervane: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mwvnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mwvn-*.tmp")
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

func mwvnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// ---------------------------------------------------------------------------
// Geometry Helpers
// ---------------------------------------------------------------------------

type mwvnVec3 struct{ x, y, z float64 }

func mwvnV3(x, y, z float64) mwvnVec3 { return mwvnVec3{x, y, z} }

func (v mwvnVec3) add(o mwvnVec3) mwvnVec3 { return mwvnVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mwvnVec3) sub(o mwvnVec3) mwvnVec3 { return mwvnVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mwvnVec3) mul(s float64) mwvnVec3  { return mwvnVec3{v.x * s, v.y * s, v.z * s} }

func (v mwvnVec3) cross(o mwvnVec3) mwvnVec3 {
	return mwvnVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mwvnVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mwvnVec3) norm() mwvnVec3 {
	l := v.len()
	if l < 1e-12 {
		return mwvnVec3{0, 1, 0}
	}
	return mwvnVec3{v.x / l, v.y / l, v.z / l}
}

func mwvnRotY(v mwvnVec3, rad float64) mwvnVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mwvnVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mwvnRotZ(v mwvnVec3, rad float64) mwvnVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mwvnVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

func (s *mwvnSubmesh) addVert(p, n mwvnVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mwvnSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mwvnSubmesh) addQuadFlat(p0, p1, p2, p3 mwvnVec3) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := s.addVert(p0, n, 0, 0)
	i1 := s.addVert(p1, n, 1, 0)
	i2 := s.addVert(p2, n, 1, 1)
	i3 := s.addVert(p3, n, 0, 1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

// mwvnAddBox adds a box centered at center, half-extents (hx, hy, hz), rotated by rotY around Y.
func mwvnAddBox(s *mwvnSubmesh, center mwvnVec3, hx, hy, hz, rotY float64) {
	corners := [8]mwvnVec3{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	for i := range corners {
		corners[i] = mwvnRotY(corners[i], rotY).add(center)
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		s.addQuadFlat(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]])
	}
}

// mwvnAddBoxTilted adds a box tilted around Z first, then rotated around Y, then translated.
func mwvnAddBoxTilted(s *mwvnSubmesh, center mwvnVec3, hx, hy, hz, rotZ, rotY float64) {
	corners := [8]mwvnVec3{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	for i := range corners {
		corners[i] = mwvnRotY(mwvnRotZ(corners[i], rotZ), rotY).add(center)
	}
	faces := [6][4]int{
		{4, 5, 6, 7},
		{1, 0, 3, 2},
		{5, 1, 2, 6},
		{0, 4, 7, 3},
		{7, 6, 2, 3},
		{0, 1, 5, 4},
	}
	for _, f := range faces {
		s.addQuadFlat(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]])
	}
}

// mwvnAddCylinder adds a vertical tapered cylinder from y0 (radius r0) to y1 (radius r1).
func mwvnAddCylinder(s *mwvnSubmesh, cx, cz, y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	h := y1 - y0
	slope := (r0 - r1) / math.Max(math.Abs(h), 1e-6)
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mwvnV3(ca, slope, sa).norm()
		ring0[i] = s.addVert(mwvnV3(cx+r0*ca, y0, cz+r0*sa), n, u, 0)
		ring1[i] = s.addVert(mwvnV3(cx+r1*ca, y1, cz+r1*sa), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring1[i], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring0[i+1])
	}
	if capBot && r0 > 1e-6 {
		cIdx := s.addVert(mwvnV3(cx, y0, cz), mwvnV3(0, -1, 0), 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = s.addVert(mwvnV3(cx+r0*ca, y0, cz+r0*sa), mwvnV3(0, -1, 0), 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i], capRing[(i+1)%segs])
		}
	}
	if capTop && r1 > 1e-6 {
		cIdx := s.addVert(mwvnV3(cx, y1, cz), mwvnV3(0, 1, 0), 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = s.addVert(mwvnV3(cx+r1*ca, y1, cz+r1*sa), mwvnV3(0, 1, 0), 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[(i+1)%segs], capRing[i])
		}
	}
}

// mwvnAddTube adds a tapered cylinder connecting point a (radius ra) to point b (radius rb).
func mwvnAddTube(s *mwvnSubmesh, a, b mwvnVec3, ra, rb float64, segs int, capEnds bool) {
	if segs < 3 {
		segs = 3
	}
	axis := b.sub(a)
	length := axis.len()
	if length < 1e-7 {
		return
	}
	dir := axis.mul(1.0 / length)
	up := mwvnV3(0, 1, 0)
	if math.Abs(dir.y) > 0.95 {
		up = mwvnV3(1, 0, 0)
	}
	uAxis := up.cross(dir).norm()
	vAxis := dir.cross(uAxis).norm()

	slope := (ra - rb) / length
	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uAxis.mul(ca).add(vAxis.mul(sa))
		n := radial.add(dir.mul(slope)).norm()
		ringA[i] = s.addVert(a.add(radial.mul(ra)), n, u, 0)
		ringB[i] = s.addVert(b.add(radial.mul(rb)), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ringA[i], ringA[i+1], ringB[i+1])
		s.addTri(ringA[i], ringB[i+1], ringB[i])
	}
	if capEnds {
		if ra > 1e-6 {
			cA := s.addVert(a, dir.mul(-1), 0.5, 0.5)
			capA := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				ang := float64(i) * 2 * math.Pi / float64(segs)
				radial := uAxis.mul(math.Cos(ang)).add(vAxis.mul(math.Sin(ang)))
				capA[i] = s.addVert(a.add(radial.mul(ra)), dir.mul(-1), 0.5, 0.5)
			}
			for i := 0; i < segs; i++ {
				s.addTri(cA, capA[(i+1)%segs], capA[i])
			}
		}
		if rb > 1e-6 {
			cB := s.addVert(b, dir, 0.5, 0.5)
			capB := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				ang := float64(i) * 2 * math.Pi / float64(segs)
				radial := uAxis.mul(math.Cos(ang)).add(vAxis.mul(math.Sin(ang)))
				capB[i] = s.addVert(b.add(radial.mul(rb)), dir, 0.5, 0.5)
			}
			for i := 0; i < segs; i++ {
				s.addTri(cB, capB[i], capB[(i+1)%segs])
			}
		}
	}
}

// mwvnAddSphere adds a UV sphere centered at c with radius r.
func mwvnAddSphere(s *mwvnSubmesh, c mwvnVec3, r float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	grid := make([][]uint32, rings+1)
	for iy := 0; iy <= rings; iy++ {
		v := float64(iy) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[iy] = make([]uint32, segs+1)
		for ix := 0; ix <= segs; ix++ {
			u := float64(ix) / float64(segs)
			theta := u * 2 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			p := mwvnV3(c.x+r*nx, c.y+r*ny, c.z+r*nz)
			grid[iy][ix] = s.addVert(p, mwvnV3(nx, ny, nz), u, v)
		}
	}
	for iy := 0; iy < rings; iy++ {
		for ix := 0; ix < segs; ix++ {
			a := grid[iy][ix]
			b := grid[iy+1][ix]
			d := grid[iy][ix+1]
			e := grid[iy+1][ix+1]
			if iy != 0 {
				s.addTri(a, d, b)
			}
			if iy != rings-1 {
				s.addTri(b, d, e)
			}
		}
	}
}

// mwvnAddLathe revolves a profile of (radius, y) pairs around the vertical axis at (cx, cz).
func mwvnAddLathe(s *mwvnSubmesh, cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nProf := len(profile)
	rings := make([][]uint32, nProf)
	for j := 0; j < nProf; j++ {
		r := profile[j][0]
		y := profile[j][1]
		var dr, dy float64
		if j == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if j == nProf-1 {
			dr = profile[j][0] - profile[j-1][0]
			dy = profile[j][1] - profile[j-1][1]
		} else {
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		v := float64(j) / float64(nProf-1)
		rings[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Outward normal for ascending y profile: (dy*ca, -dr, dy*sa)
			n := mwvnV3(dy*ca, -dr, dy*sa).norm()
			p := mwvnV3(cx+r*ca, y, cz+r*sa)
			rings[j][i] = s.addVert(p, n, u, v)
		}
	}
	for j := 0; j < nProf-1; j++ {
		for i := 0; i < segs; i++ {
			s.addTri(rings[j][i], rings[j+1][i], rings[j+1][i+1])
			s.addTri(rings[j][i], rings[j+1][i+1], rings[j][i+1])
		}
	}
}

// mwvnAddHollowCup adds a shelled hemispherical wind cup centered at c, opening in direction openDir.
func mwvnAddHollowCup(s *mwvnSubmesh, c, openDir mwvnVec3, rOut, thickness float64, rings, segs int) {
	dir := openDir.norm()
	up := mwvnV3(0, 1, 0)
	if math.Abs(dir.y) > 0.95 {
		up = mwvnV3(1, 0, 0)
	}
	uAxis := up.cross(dir).norm()
	vAxis := dir.cross(uAxis).norm()
	rIn := math.Max(rOut-thickness, rOut*0.55)

	outer := make([][]uint32, rings+1)
	inner := make([][]uint32, rings+1)
	for iy := 0; iy <= rings; iy++ {
		v := float64(iy) / float64(rings)
		// phi=0 at back apex (-dir), phi=pi/2 at open rim
		phi := v * (math.Pi * 0.5)
		sp, cp := math.Sin(phi), math.Cos(phi)
		outer[iy] = make([]uint32, segs+1)
		inner[iy] = make([]uint32, segs+1)
		for ix := 0; ix <= segs; ix++ {
			u := float64(ix) / float64(segs)
			ang := u * 2 * math.Pi
			radial := uAxis.mul(math.Cos(ang)).add(vAxis.mul(math.Sin(ang)))
			nOut := radial.mul(sp).add(dir.mul(-cp)).norm()
			pOut := c.add(nOut.mul(rOut))
			pIn := c.add(nOut.mul(rIn))
			outer[iy][ix] = s.addVert(pOut, nOut, u, v)
			inner[iy][ix] = s.addVert(pIn, nOut.mul(-1), u, v)
		}
	}
	for iy := 0; iy < rings; iy++ {
		for ix := 0; ix < segs; ix++ {
			s.addTri(outer[iy][ix], outer[iy][ix+1], outer[iy+1][ix+1])
			s.addTri(outer[iy][ix], outer[iy+1][ix+1], outer[iy+1][ix])
			s.addTri(inner[iy][ix], inner[iy+1][ix+1], inner[iy][ix+1])
			s.addTri(inner[iy][ix], inner[iy+1][ix], inner[iy+1][ix+1])
		}
	}
	// Rim annulus connecting outer[rings] and inner[rings]
	rimOut := make([]uint32, segs+1)
	rimIn := make([]uint32, segs+1)
	for ix := 0; ix <= segs; ix++ {
		u := float64(ix) / float64(segs)
		ang := u * 2 * math.Pi
		radial := uAxis.mul(math.Cos(ang)).add(vAxis.mul(math.Sin(ang)))
		rimOut[ix] = s.addVert(c.add(radial.mul(rOut)), dir, u, 1)
		rimIn[ix] = s.addVert(c.add(radial.mul(rIn)), dir, u, 0)
	}
	for ix := 0; ix < segs; ix++ {
		s.addTri(rimOut[ix], rimOut[ix+1], rimIn[ix+1])
		s.addTri(rimOut[ix], rimIn[ix+1], rimIn[ix])
	}
}

// mwvnAddExtrudedPolygon extrudes a 2D CCW polygon in the XY plane by [-halfZ, +halfZ],
// offsets by (0, baseY, 0), and rotates around Y by rotY.
func mwvnAddExtrudedPolygon(s *mwvnSubmesh, poly [][2]float64, halfZ, baseY, rotY float64) {
	n := len(poly)
	if n < 3 {
		return
	}
	// Ensure CCW winding in XY plane.
	area := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area += poly[i][0]*poly[j][1] - poly[j][0]*poly[i][1]
	}
	pts := make([][2]float64, n)
	copy(pts, poly)
	if area < 0 {
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			pts[i], pts[j] = pts[j], pts[i]
		}
	}

	tris := mwvnTriangulate2D(pts)
	frontN := mwvnRotY(mwvnV3(0, 0, 1), rotY)
	backN := mwvnRotY(mwvnV3(0, 0, -1), rotY)

	frontIdx := make([]uint32, n)
	backIdx := make([]uint32, n)
	for i, pt := range pts {
		pf := mwvnRotY(mwvnV3(pt[0], pt[1]+baseY, +halfZ), rotY)
		pb := mwvnRotY(mwvnV3(pt[0], pt[1]+baseY, -halfZ), rotY)
		frontIdx[i] = s.addVert(pf, frontN, pt[0], pt[1])
		backIdx[i] = s.addVert(pb, backN, pt[0], pt[1])
	}
	for i := 0; i+2 < len(tris); i += 3 {
		a, b, c := tris[i], tris[i+1], tris[i+2]
		s.addTri(frontIdx[a], frontIdx[b], frontIdx[c])
		s.addTri(backIdx[a], backIdx[c], backIdx[b])
	}

	// Side walls
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := mwvnRotY(mwvnV3(pts[i][0], pts[i][1]+baseY, +halfZ), rotY)
		p1 := mwvnRotY(mwvnV3(pts[j][0], pts[j][1]+baseY, +halfZ), rotY)
		p2 := mwvnRotY(mwvnV3(pts[j][0], pts[j][1]+baseY, -halfZ), rotY)
		p3 := mwvnRotY(mwvnV3(pts[i][0], pts[i][1]+baseY, -halfZ), rotY)
		s.addQuadFlat(p0, p3, p2, p1)
	}
}

// mwvnTriangulate2D performs ear-clipping triangulation on a simple CCW 2D polygon.
func mwvnTriangulate2D(pts [][2]float64) []int {
	n := len(pts)
	if n < 3 {
		return nil
	}
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	out := make([]int, 0, (n-2)*3)

	cross2 := func(a, b, c [2]float64) float64 {
		return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
	}
	inTri := func(p, a, b, c [2]float64) bool {
		c1 := cross2(a, b, p)
		c2 := cross2(b, c, p)
		c3 := cross2(c, a, p)
		return c1 >= -1e-9 && c2 >= -1e-9 && c3 >= -1e-9
	}

	guard := n * n
	for len(idx) > 3 && guard > 0 {
		guard--
		m := len(idx)
		clipped := false
		for i := 0; i < m; i++ {
			ia := idx[(i+m-1)%m]
			ib := idx[i]
			ic := idx[(i+1)%m]
			a, b, c := pts[ia], pts[ib], pts[ic]
			if cross2(a, b, c) <= 1e-9 {
				continue
			}
			contains := false
			for j := 0; j < m; j++ {
				k := idx[j]
				if k == ia || k == ib || k == ic {
					continue
				}
				if inTri(pts[k], a, b, c) {
					contains = true
					break
				}
			}
			if !contains {
				out = append(out, ia, ib, ic)
				idx = append(idx[:i], idx[i+1:]...)
				clipped = true
				break
			}
		}
		if !clipped {
			// Fallback fan if polygon had nearly collinear vertices.
			for i := 1; i+1 < len(idx); i++ {
				out = append(out, idx[0], idx[i], idx[i+1])
			}
			return out
		}
	}
	if len(idx) == 3 {
		out = append(out, idx[0], idx[1], idx[2])
	}
	return out
}

// ---------------------------------------------------------------------------
// Shared Architectural Components
// ---------------------------------------------------------------------------

// mwvnAddRidgeSaddle builds an A-frame roof ridge mount grounded near y = 0.
func mwvnAddRidgeSaddle(mount, accent *mwvnSubmesh, width, depth, pitchH float64, ornate bool) float64 {
	// Two pitched roof plates meeting at ridge y = pitchH.
	slopeLen := math.Hypot(width*0.5, pitchH)
	slopeAng := math.Atan2(pitchH, width*0.5)
	plateThick := 0.016

	// Left and right sloped saddle wings
	mwvnAddBoxTilted(mount, mwvnV3(-width*0.25, pitchH*0.5, 0), slopeLen*0.5, plateThick*0.5, depth*0.5, slopeAng, 0)
	mwvnAddBoxTilted(mount, mwvnV3(+width*0.25, pitchH*0.5, 0), slopeLen*0.5, plateThick*0.5, depth*0.5, -slopeAng, 0)

	// Ridge cap collar block & socket
	mwvnAddBox(mount, mwvnV3(0, pitchH+0.025, 0), 0.055, 0.032, depth*0.42, 0)
	mwvnAddCylinder(mount, 0, 0, pitchH+0.04, pitchH+0.13, 0.042, 0.030, 12, true, true)

	// Corner mounting bolts on saddle wings
	boltZ := depth * 0.34
	boltX := width * 0.36
	boltY := pitchH * 0.28
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mwvnAddSphere(accent, mwvnV3(sx*boltX, boltY+0.012, sz*boltZ), 0.012, 6, 8)
		}
	}
	if ornate {
		// Decorative corner brackets along the ridge
		for _, sz := range []float64{-1, 1} {
			mwvnAddBox(mount, mwvnV3(0, pitchH+0.048, sz*depth*0.44), 0.024, 0.035, 0.016, 0)
		}
	}
	return pitchH + 0.13
}

// mwvnAddCardinalCrossbars builds N/E/S/W compass crossbars with 3D block letters at y = baseY.
func mwvnAddCardinalCrossbars(primary, accent *mwvnSubmesh, baseY, armLen float64, waveScrolls bool) {
	// Central mounting collar
	mwvnAddCylinder(primary, 0, 0, baseY-0.032, baseY+0.032, 0.034, 0.034, 12, true, true)

	// N-S bar along Z, E-W bar along X (slightly staggered in Y like real ironwork)
	mwvnAddTube(primary, mwvnV3(0, baseY-0.008, -armLen), mwvnV3(0, baseY-0.008, +armLen), 0.010, 0.010, 10, true)
	mwvnAddTube(primary, mwvnV3(-armLen, baseY+0.008, 0), mwvnV3(+armLen, baseY+0.008, 0), 0.010, 0.010, 10, true)

	if waveScrolls {
		// Decorative curved scroll brackets under each cardinal arm
		for k := 0; k < 4; k++ {
			ang := float64(k) * math.Pi * 0.5
			prev := mwvnRotY(mwvnV3(0.035, baseY-0.07, 0), ang)
			for s := 1; s <= 5; s++ {
				t := float64(s) / 5.0
				rx := 0.035 + t*(armLen*0.58)
				ry := baseY - 0.07 + 0.055*math.Sin(t*math.Pi*1.15)
				cur := mwvnRotY(mwvnV3(rx, ry, 0), ang)
				mwvnAddTube(accent, prev, cur, 0.007, 0.007, 8, true)
				prev = cur
			}
		}
	}

	// End finial spheres & 3D cardinal letters:
	// N at -Z, S at +Z, E at +X, W at -X.
	letterH := 0.11
	letterY := baseY + 0.085
	mwvnAddSphere(accent, mwvnV3(0, baseY-0.008, -armLen), 0.018, 8, 10)
	mwvnAddSphere(accent, mwvnV3(0, baseY-0.008, +armLen), 0.018, 8, 10)
	mwvnAddSphere(accent, mwvnV3(+armLen, baseY+0.008, 0), 0.018, 8, 10)
	mwvnAddSphere(accent, mwvnV3(-armLen, baseY+0.008, 0), 0.018, 8, 10)

	mwvnAddLetter(accent, 'N', mwvnV3(0, letterY, -armLen*0.86), letterH, 0)
	mwvnAddLetter(accent, 'S', mwvnV3(0, letterY, +armLen*0.86), letterH, math.Pi)
	mwvnAddLetter(accent, 'E', mwvnV3(+armLen*0.86, letterY, 0), letterH, -math.Pi*0.5)
	mwvnAddLetter(accent, 'W', mwvnV3(-armLen*0.86, letterY, 0), letterH, math.Pi*0.5)
}

// mwvnAddLetter constructs a crisp 3D stroked letter ('N', 'E', 'S', 'W') centered at c.
func mwvnAddLetter(s *mwvnSubmesh, ch rune, c mwvnVec3, h, rotY float64) {
	w := h * 0.68
	t := h * 0.13 // stroke thickness
	d := h * 0.12 // depth
	addSeg := func(x0, y0, x1, y1 float64) {
		p0 := mwvnRotY(mwvnV3(x0, y0, 0), rotY).add(c)
		p1 := mwvnRotY(mwvnV3(x1, y1, 0), rotY).add(c)
		mwvnAddTube(s, p0, p1, t*0.5, t*0.5, 6, true)
	}
	addBar := func(cx, cy, hx, hy float64) {
		p := mwvnRotY(mwvnV3(cx, cy, 0), rotY).add(c)
		mwvnAddBox(s, p, hx, hy, d*0.5, rotY)
	}
	hh := h * 0.5
	hw := w * 0.5
	switch ch {
	case 'N':
		addBar(-hw, 0, t*0.5, hh)
		addBar(+hw, 0, t*0.5, hh)
		addSeg(-hw, +hh*0.92, +hw, -hh*0.92)
	case 'E':
		addBar(-hw, 0, t*0.5, hh)
		addBar(0, +hh-t*0.5, hw, t*0.5)
		addBar(-hw*0.12, 0, hw*0.85, t*0.5)
		addBar(0, -hh+t*0.5, hw, t*0.5)
	case 'S':
		addBar(0, +hh-t*0.5, hw, t*0.5)
		addBar(0, 0, hw, t*0.5)
		addBar(0, -hh+t*0.5, hw, t*0.5)
		addBar(-hw+t*0.5, +hh*0.5, t*0.5, hh*0.5)
		addBar(+hw-t*0.5, -hh*0.5, t*0.5, hh*0.5)
	case 'W':
		addSeg(-hw*1.1, +hh, -hw*0.55, -hh)
		addSeg(-hw*0.55, -hh, 0, +hh*0.15)
		addSeg(0, +hh*0.15, +hw*0.55, -hh)
		addSeg(+hw*0.55, -hh, +hw*1.1, +hh)
	}
}

// mwvnAddArrowPointer builds a rotating horizontal arrow assembly along +X rotated by headingRad.
func mwvnAddArrowPointer(primary, accent *mwvnSubmesh, y, halfLen, headingRad float64, gothic bool) {
	pTail := mwvnRotY(mwvnV3(-halfLen, y, 0), headingRad)
	pHead := mwvnRotY(mwvnV3(+halfLen, y, 0), headingRad)
	mwvnAddTube(primary, pTail, pHead, 0.013, 0.013, 10, true)

	// Center swivel bushing
	mwvnAddCylinder(accent, 0, 0, y-0.028, y+0.028, 0.026, 0.026, 12, true, true)

	// Arrowhead silhouette pointing +X
	headPoly := [][2]float64{
		{halfLen - 0.04, 0.0},
		{halfLen - 0.14, 0.075},
		{halfLen + 0.13, 0.0},
		{halfLen - 0.14, -0.075},
	}
	if gothic {
		headPoly = [][2]float64{
			{halfLen - 0.02, 0.0},
			{halfLen - 0.16, 0.095},
			{halfLen - 0.08, 0.030},
			{halfLen + 0.17, 0.0},
			{halfLen - 0.08, -0.030},
			{halfLen - 0.16, -0.095},
		}
	}
	mwvnAddExtrudedPolygon(accent, headPoly, 0.008, y, headingRad)

	// Fletching tail silhouette at -X
	tailPoly := [][2]float64{
		{-halfLen + 0.06, 0.0},
		{-halfLen - 0.11, 0.085},
		{-halfLen - 0.04, 0.015},
		{-halfLen - 0.12, 0.0},
		{-halfLen - 0.04, -0.015},
		{-halfLen - 0.11, -0.085},
	}
	mwvnAddExtrudedPolygon(accent, tailPoly, 0.007, y, headingRad)
}

// mwvnAddRoosterCrest builds a stylized rooster silhouette standing on the arrow at arrowY.
func mwvnAddRoosterCrest(primary, accent *mwvnSubmesh, arrowY, headingRad, scale, tailLift float64) {
	scalePoly := func(pts [][2]float64) [][2]float64 {
		out := make([][2]float64, len(pts))
		for i, p := range pts {
			out[i] = [2]float64{p[0] * scale, p[1] * scale}
		}
		return out
	}

	// Legs anchoring rooster to arrow shaft
	for _, lx := range []float64{-0.035, 0.035} {
		a := mwvnRotY(mwvnV3(lx*scale, arrowY, 0), headingRad)
		b := mwvnRotY(mwvnV3((lx+0.015)*scale, arrowY+0.12*scale, 0), headingRad)
		mwvnAddTube(primary, a, b, 0.009*scale, 0.008*scale, 8, true)
	}

	// Main rooster body, arched neck, head, beak, and sweeping tail
	body := scalePoly([][2]float64{
		{-0.06, 0.11},
		{0.06, 0.11},
		{0.15, 0.16},
		{0.20, 0.26},
		{0.22, 0.37},
		{0.27, 0.42},
		{0.34, 0.40}, // beak tip
		{0.27, 0.37},
		{0.25, 0.33}, // wattle
		{0.21, 0.34},
		{0.17, 0.44}, // head top
		{0.12, 0.42},
		{0.10, 0.31}, // neck back
		{0.02, 0.25}, // saddle back
		{-0.08, 0.28},
		{-0.18, 0.39 + tailLift}, // upper tail plume
		{-0.30, 0.42 + tailLift},
		{-0.36, 0.33 + tailLift},
		{-0.26, 0.31},
		{-0.33, 0.24}, // mid tail feather
		{-0.24, 0.22},
		{-0.18, 0.16},
	})
	mwvnAddExtrudedPolygon(primary, body, 0.016*scale, arrowY, headingRad)

	// Sculpted wing & comb accent relief
	comb := scalePoly([][2]float64{
		{0.13, 0.43},
		{0.16, 0.49},
		{0.19, 0.45},
		{0.22, 0.50},
		{0.25, 0.45},
		{0.27, 0.48},
		{0.28, 0.42},
		{0.17, 0.42},
	})
	mwvnAddExtrudedPolygon(accent, comb, 0.010*scale, arrowY, headingRad)

	// Layered wing relief on both sides of body
	wing := scalePoly([][2]float64{
		{-0.06, 0.16},
		{0.08, 0.16},
		{0.11, 0.23},
		{0.01, 0.24},
		{-0.09, 0.21},
	})
	mwvnAddExtrudedPolygon(accent, wing, 0.022*scale, arrowY, headingRad)
}

// ---------------------------------------------------------------------------
// Preset Builders
// ---------------------------------------------------------------------------

func mwvnBuildRooster(bufs *mwvnBuffers, rng *mwvnRNG, headingRad float64, cardinals bool) {
	mastBase := mwvnAddRidgeSaddle(&bufs.mount, &bufs.accent, 0.44, 0.32, 0.18, false)
	// Decorative base trim strip along ridge
	mwvnAddBox(&bufs.roof, mwvnV3(0, 0.012, 0), 0.23, 0.012, 0.17, 0)

	// Central vertical mast
	mastTop := mastBase + 1.05
	mwvnAddCylinder(&bufs.primary, 0, 0, mastBase, mastTop, 0.020, 0.014, 14, true, true)

	// Turned decorative lathe collar & gilded orbs
	mwvnAddLathe(&bufs.accent, 0, 0, [][2]float64{
		{0.022, mastBase + 0.08},
		{0.052, mastBase + 0.12},
		{0.036, mastBase + 0.16},
		{0.048, mastBase + 0.20},
		{0.020, mastBase + 0.24},
	}, 16)
	mwvnAddSphere(&bufs.accent, mwvnV3(0, mastBase+0.34, 0), 0.058, 12, 16)
	mwvnAddSphere(&bufs.accent, mwvnV3(0, mastBase+0.78, 0), 0.040, 10, 14)

	if cardinals {
		mwvnAddCardinalCrossbars(&bufs.primary, &bufs.accent, mastBase+0.56, 0.40, false)
	}

	arrowY := mastTop - 0.04
	mwvnAddArrowPointer(&bufs.primary, &bufs.accent, arrowY, 0.48, headingRad, false)
	mwvnAddRoosterCrest(&bufs.primary, &bufs.accent, arrowY, headingRad, 1.0, rng.rangeF(-0.02, 0.03))
}

func mwvnBuildDragon(bufs *mwvnBuffers, rng *mwvnRNG, headingRad float64, cardinals bool) {
	mastBase := mwvnAddRidgeSaddle(&bufs.mount, &bufs.accent, 0.48, 0.34, 0.20, true)
	mwvnAddBox(&bufs.roof, mwvnV3(0, 0.014, 0), 0.25, 0.014, 0.18, 0)

	// Gothic octagonal spire mast with spiked collars
	mastTop := mastBase + 1.18
	mwvnAddCylinder(&bufs.primary, 0, 0, mastBase, mastTop, 0.024, 0.014, 8, true, true)
	mwvnAddLathe(&bufs.primary, 0, 0, [][2]float64{
		{0.026, mastBase + 0.10},
		{0.064, mastBase + 0.15},
		{0.030, mastBase + 0.20},
		{0.052, mastBase + 0.24},
		{0.022, mastBase + 0.28},
	}, 8)

	// 4 gothic buttress scrolls around lower spire
	for k := 0; k < 4; k++ {
		ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
		p0 := mwvnRotY(mwvnV3(0.11, mastBase+0.02, 0), ang)
		p1 := mwvnRotY(mwvnV3(0.06, mastBase+0.18, 0), ang)
		p2 := mwvnRotY(mwvnV3(0.024, mastBase+0.30, 0), ang)
		mwvnAddTube(&bufs.primary, p0, p1, 0.010, 0.008, 6, true)
		mwvnAddTube(&bufs.primary, p1, p2, 0.008, 0.007, 6, true)
	}

	mwvnAddSphere(&bufs.accent, mwvnV3(0, mastBase+0.40, 0), 0.052, 10, 12)
	mwvnAddSphere(&bufs.accent, mwvnV3(0, mastBase+0.86, 0), 0.038, 10, 12)

	if cardinals {
		mwvnAddCardinalCrossbars(&bufs.primary, &bufs.accent, mastBase+0.62, 0.44, true)
	}

	arrowY := mastTop - 0.04
	mwvnAddArrowPointer(&bufs.primary, &bufs.accent, arrowY, 0.56, headingRad, true)

	wingSpread := rng.rangeF(-0.02, 0.03)
	// Winged dragon crest silhouette perched on the gothic spear
	dragonBody := [][2]float64{
		{-0.38, 0.18}, // barbed tail tip
		{-0.32, 0.25},
		{-0.26, 0.14},
		{-0.16, 0.08},
		{-0.04, 0.09},
		{0.10, 0.11},
		{0.20, 0.18},
		{0.27, 0.28}, // neck front
		{0.37, 0.28}, // snout
		{0.31, 0.23}, // open jaw
		{0.35, 0.21},
		{0.26, 0.22},
		{0.20, 0.31}, // horn base
		{0.14, 0.39}, // swept horn
		{0.17, 0.30},
		{0.10, 0.24}, // neck back
		{-0.02, 0.21},
		{-0.15, 0.16},
		{-0.25, 0.20},
		{-0.33, 0.29},
	}
	mwvnAddExtrudedPolygon(&bufs.primary, dragonBody, 0.015, arrowY, headingRad)

	// Swept bat-like wings rising above the dragon's back (angled slightly out in Z via thickness/accent)
	wingPoly := [][2]float64{
		{-0.06, 0.18},
		{0.08, 0.19},
		{0.13, 0.45 + wingSpread},
		{0.02, 0.52 + wingSpread},
		{-0.05, 0.42 + wingSpread},
		{-0.14, 0.48 + wingSpread},
		{-0.20, 0.36},
		{-0.12, 0.30},
		{-0.18, 0.23},
	}
	mwvnAddExtrudedPolygon(&bufs.accent, wingPoly, 0.011, arrowY, headingRad)

	// Claws gripping arrow shaft
	for _, cx := range []float64{-0.05, 0.09} {
		a := mwvnRotY(mwvnV3(cx, arrowY, 0), headingRad)
		b := mwvnRotY(mwvnV3(cx+0.02, arrowY+0.11, 0), headingRad)
		mwvnAddTube(&bufs.primary, a, b, 0.011, 0.009, 8, true)
	}
}

func mwvnBuildShip(bufs *mwvnBuffers, rng *mwvnRNG, headingRad float64, cardinals bool) {
	mastBase := mwvnAddRidgeSaddle(&bufs.mount, &bufs.accent, 0.44, 0.32, 0.17, false)
	mwvnAddBox(&bufs.roof, mwvnV3(0, 0.012, 0), 0.23, 0.012, 0.17, 0)

	mastTop := mastBase + 1.08
	mwvnAddCylinder(&bufs.primary, 0, 0, mastBase, mastTop, 0.021, 0.015, 14, true, true)
	mwvnAddSphere(&bufs.accent, mwvnV3(0, mastBase+0.24, 0), 0.055, 12, 16)
	mwvnAddSphere(&bufs.accent, mwvnV3(0, mastBase+0.78, 0), 0.042, 10, 14)

	if cardinals {
		mwvnAddCardinalCrossbars(&bufs.primary, &bufs.accent, mastBase+0.52, 0.42, true)
	}

	arrowY := mastTop - 0.04
	mwvnAddArrowPointer(&bufs.primary, &bufs.accent, arrowY, 0.52, headingRad, false)

	// Tall sailing ship silhouette above arrow
	billow := rng.rangeF(0.0, 0.025)
	hull := [][2]float64{
		{-0.28, 0.11}, // stern
		{-0.22, 0.05},
		{0.20, 0.05},
		{0.30, 0.12},
		{0.42, 0.19}, // bowsprit tip
		{0.26, 0.15},
		{0.20, 0.14},
		{-0.18, 0.14},
		{-0.27, 0.19}, // quarterdeck
	}
	mwvnAddExtrudedPolygon(&bufs.primary, hull, 0.018, arrowY, headingRad)

	// Supporting struts from arrow to keel
	for _, kx := range []float64{-0.12, 0.12} {
		a := mwvnRotY(mwvnV3(kx, arrowY, 0), headingRad)
		b := mwvnRotY(mwvnV3(kx, arrowY+0.06, 0), headingRad)
		mwvnAddTube(&bufs.primary, a, b, 0.009, 0.009, 8, true)
	}

	// Three ship masts + billowing square sails
	masts := []struct {
		x, h, sailW float64
	}{
		{-0.16, 0.34, 0.11},
		{0.01, 0.46, 0.15},
		{0.17, 0.37, 0.12},
	}
	for _, m := range masts {
		p0 := mwvnRotY(mwvnV3(m.x, arrowY+0.12, 0), headingRad)
		p1 := mwvnRotY(mwvnV3(m.x, arrowY+0.12+m.h, 0), headingRad)
		mwvnAddTube(&bufs.primary, p0, p1, 0.008, 0.005, 8, true)

		// Lower and upper billowing sails in accent material
		hw := m.sailW * 0.5
		yLo := 0.17
		yMid := 0.17 + m.h*0.42
		yHi := 0.17 + m.h*0.78
		lowerSail := [][2]float64{
			{m.x - hw, yLo},
			{m.x + hw + billow, yLo + 0.01},
			{m.x + hw*0.95 + billow*1.4, (yLo + yMid) * 0.5},
			{m.x + hw*0.88, yMid},
			{m.x - hw*0.88, yMid},
			{m.x - hw*0.75 + billow*0.6, (yLo + yMid) * 0.5},
		}
		mwvnAddExtrudedPolygon(&bufs.accent, lowerSail, 0.008, arrowY, headingRad)

		upperSail := [][2]float64{
			{m.x - hw*0.78, yMid + 0.02},
			{m.x + hw*0.78 + billow, yMid + 0.025},
			{m.x + hw*0.65, yHi},
			{m.x - hw*0.65, yHi},
		}
		mwvnAddExtrudedPolygon(&bufs.accent, upperSail, 0.007, arrowY, headingRad)
	}
}

func mwvnBuildAnemometer(bufs *mwvnBuffers, rng *mwvnRNG, headingRad float64, cardinals bool) {
	// Tripod mount with 3 tubular legs and circular foot pads grounded at y = 0
	legRadius := 0.34
	hubY := 0.42
	for k := 0; k < 3; k++ {
		ang := float64(k) * (2 * math.Pi / 3.0)
		fx := legRadius * math.Cos(ang)
		fz := legRadius * math.Sin(ang)
		// Foot pad
		mwvnAddCylinder(&bufs.mount, fx, fz, 0, 0.022, 0.048, 0.044, 12, true, true)
		// Diagonal leg to central collar
		mwvnAddTube(&bufs.mount, mwvnV3(fx, 0.02, fz), mwvnV3(0, hubY, 0), 0.018, 0.016, 10, true)
		// Horizontal brace strut
		mwvnAddTube(&bufs.mount, mwvnV3(fx*0.58, hubY*0.44, fz*0.58), mwvnV3(0, hubY*0.44, 0), 0.011, 0.011, 8, true)
	}
	// Central tripod hub & vertical anodized mast
	mwvnAddCylinder(&bufs.mount, 0, 0, hubY*0.36, hubY+0.08, 0.042, 0.036, 14, true, true)
	mastTop := 1.48
	mwvnAddCylinder(&bufs.primary, 0, 0, hubY, mastTop, 0.024, 0.022, 16, true, true)

	// Solar radiation shield (stacked white louvered plates) mounted on side bracket
	shieldX := 0.14
	shieldY := 0.88
	mwvnAddTube(&bufs.mount, mwvnV3(0, shieldY, 0), mwvnV3(shieldX, shieldY, 0), 0.012, 0.012, 8, true)
	mwvnAddCylinder(&bufs.roof, shieldX, 0, shieldY-0.08, shieldY+0.08, 0.048, 0.048, 16, true, true)
	for p := 0; p < 5; p++ {
		py := shieldY - 0.065 + float64(p)*0.032
		mwvnAddCylinder(&bufs.roof, shieldX, 0, py, py+0.014, 0.072, 0.064, 16, true, true)
	}

	if cardinals {
		mwvnAddCardinalCrossbars(&bufs.primary, &bufs.accent, 1.14, 0.34, false)
	}

	// Sensor T-bar cross-arm at mastTop
	mwvnAddCylinder(&bufs.roof, 0, 0, mastTop-0.05, mastTop+0.05, 0.044, 0.044, 16, true, true)
	crossHalf := 0.34
	mwvnAddTube(&bufs.primary, mwvnV3(-crossHalf, mastTop, 0), mwvnV3(+crossHalf, mastTop, 0), 0.016, 0.016, 12, true)

	// Left side (-X): 3-cup spinning hemispherical anemometer rotor
	rotorX := -crossHalf
	rotorY := mastTop + 0.16
	mwvnAddCylinder(&bufs.roof, rotorX, 0, mastTop-0.02, mastTop+0.09, 0.034, 0.030, 14, true, true)
	mwvnAddCylinder(&bufs.primary, rotorX, 0, mastTop+0.09, rotorY+0.03, 0.012, 0.012, 12, true, true)
	mwvnAddCylinder(&bufs.primary, rotorX, 0, rotorY-0.015, rotorY+0.025, 0.028, 0.022, 12, true, true)

	spinPhase := rng.rangeF(0, 2*math.Pi)
	cupArmLen := 0.21
	for c := 0; c < 3; c++ {
		ang := spinPhase + float64(c)*(2*math.Pi/3.0)
		dirRadial := mwvnV3(math.Cos(ang), 0, math.Sin(ang))
		dirTangential := mwvnV3(-math.Sin(ang), 0, math.Cos(ang))
		armEnd := mwvnV3(rotorX, rotorY, 0).add(dirRadial.mul(cupArmLen))
		mwvnAddTube(&bufs.primary, mwvnV3(rotorX, rotorY, 0), armEnd, 0.008, 0.007, 8, true)
		mwvnAddHollowCup(&bufs.accent, armEnd, dirTangential, 0.055, 0.008, 8, 14)
	}

	// Right side (+X): aerodynamic wind-vane fin rotated by headingRad
	vaneX := +crossHalf
	vaneY := mastTop + 0.16
	mwvnAddCylinder(&bufs.roof, vaneX, 0, mastTop-0.02, mastTop+0.09, 0.034, 0.030, 14, true, true)
	mwvnAddCylinder(&bufs.primary, vaneX, 0, mastTop+0.09, vaneY+0.02, 0.012, 0.012, 12, true, true)

	vaneCenter := mwvnV3(vaneX, vaneY, 0)
	nosePt := vaneCenter.add(mwvnRotY(mwvnV3(+0.18, 0, 0), headingRad))
	tailPt := vaneCenter.add(mwvnRotY(mwvnV3(-0.24, 0, 0), headingRad))
	mwvnAddTube(&bufs.primary, tailPt, nosePt, 0.009, 0.009, 10, true)
	// Counterweight bullet nose
	mwvnAddSphere(&bufs.accent, nosePt, 0.026, 10, 12)
	// Swept aerodynamic tail fin
	finPoly := [][2]float64{
		{-0.10, -0.02},
		{-0.26, -0.04},
		{-0.30, 0.11},
		{-0.17, 0.09},
	}
	// Translate fin into vaneCenter frame by building directly around vaneCenter
	mwvnAddExtrudedPolygonAt(&bufs.accent, finPoly, 0.006, vaneCenter, headingRad)
}

func mwvnAddExtrudedPolygonAt(s *mwvnSubmesh, poly [][2]float64, halfZ float64, origin mwvnVec3, rotY float64) {
	n := len(poly)
	if n < 3 {
		return
	}
	area := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area += poly[i][0]*poly[j][1] - poly[j][0]*poly[i][1]
	}
	pts := make([][2]float64, n)
	copy(pts, poly)
	if area < 0 {
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			pts[i], pts[j] = pts[j], pts[i]
		}
	}
	tris := mwvnTriangulate2D(pts)
	frontN := mwvnRotY(mwvnV3(0, 0, 1), rotY)
	backN := mwvnRotY(mwvnV3(0, 0, -1), rotY)
	frontIdx := make([]uint32, n)
	backIdx := make([]uint32, n)
	for i, pt := range pts {
		pf := mwvnRotY(mwvnV3(pt[0], pt[1], +halfZ), rotY).add(origin)
		pb := mwvnRotY(mwvnV3(pt[0], pt[1], -halfZ), rotY).add(origin)
		frontIdx[i] = s.addVert(pf, frontN, pt[0], pt[1])
		backIdx[i] = s.addVert(pb, backN, pt[0], pt[1])
	}
	for i := 0; i+2 < len(tris); i += 3 {
		a, b, c := tris[i], tris[i+1], tris[i+2]
		s.addTri(frontIdx[a], frontIdx[b], frontIdx[c])
		s.addTri(backIdx[a], backIdx[c], backIdx[b])
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := mwvnRotY(mwvnV3(pts[i][0], pts[i][1], +halfZ), rotY).add(origin)
		p1 := mwvnRotY(mwvnV3(pts[j][0], pts[j][1], +halfZ), rotY).add(origin)
		p2 := mwvnRotY(mwvnV3(pts[j][0], pts[j][1], -halfZ), rotY).add(origin)
		p3 := mwvnRotY(mwvnV3(pts[i][0], pts[i][1], -halfZ), rotY).add(origin)
		s.addQuadFlat(p0, p3, p2, p1)
	}
}

func mwvnBuildCupola(bufs *mwvnBuffers, rng *mwvnRNG, headingRad float64, cardinals bool) {
	// Octagonal white-painted wooden barn cupola grounded at y = 0
	const sides = 8
	// Base plinth & flared skirt
	mwvnAddCylinder(&bufs.mount, 0, 0, 0.0, 0.34, 0.62, 0.56, sides, true, true)
	// Base water-table molding ring
	mwvnAddCylinder(&bufs.mount, 0, 0, 0.34, 0.40, 0.60, 0.58, sides, true, true)

	// Louvered octagonal middle section (y = 0.40 .. 1.08)
	louverY0, louverY1 := 0.40, 1.08
	// Recessed dark inner core behind louvers (uses primary dark/copper shadow backing)
	mwvnAddCylinder(&bufs.primary, 0, 0, louverY0, louverY1, 0.44, 0.44, sides, false, false)

	// 8 vertical corner posts + angled louver slats on each octagonal face
	postRadius := 0.51
	for k := 0; k < sides; k++ {
		ang := float64(k) * (2 * math.Pi / float64(sides))
		px := postRadius * math.Cos(ang)
		pz := postRadius * math.Sin(ang)
		mwvnAddBox(&bufs.mount, mwvnV3(px, (louverY0+louverY1)*0.5, pz), 0.045, (louverY1-louverY0)*0.5, 0.045, -ang)

		// Face midpoint angle between corner k and k+1
		faceAng := ang + math.Pi/float64(sides)
		faceR := postRadius * math.Cos(math.Pi/float64(sides))
		faceW := 2.0 * postRadius * math.Sin(math.Pi/float64(sides)) * 0.78
		for s := 0; s < 6; s++ {
			sy := louverY0 + 0.08 + float64(s)*0.102
			center := mwvnV3(faceR*math.Cos(faceAng), sy, faceR*math.Sin(faceAng))
			mwvnAddBoxTilted(&bufs.mount, center, 0.036, 0.012, faceW*0.5, -0.45, -faceAng)
		}
	}

	// Crown molding cornice at top of louver section
	mwvnAddCylinder(&bufs.mount, 0, 0, louverY1, louverY1+0.07, 0.56, 0.65, sides, true, true)
	mwvnAddCylinder(&bufs.mount, 0, 0, louverY1+0.07, louverY1+0.12, 0.65, 0.63, sides, true, true)

	// Curved ogee copper bell roof (8-sided lathe)
	roofBase := louverY1 + 0.12
	roofTop := roofBase + 0.76
	mwvnAddLathe(&bufs.roof, 0, 0, [][2]float64{
		{0.68, roofBase},
		{0.58, roofBase + 0.10},
		{0.44, roofBase + 0.24},
		{0.34, roofBase + 0.40},
		{0.22, roofBase + 0.55},
		{0.10, roofBase + 0.68},
		{0.03, roofTop},
	}, sides)

	// Finial collar & weathervane atop cupola apex
	mwvnAddSphere(&bufs.accent, mwvnV3(0, roofTop+0.04, 0), 0.065, 12, 16)
	mastTop := roofTop + 0.84
	mwvnAddCylinder(&bufs.primary, 0, 0, roofTop, mastTop, 0.018, 0.013, 12, true, true)
	mwvnAddSphere(&bufs.accent, mwvnV3(0, roofTop+0.58, 0), 0.036, 10, 12)

	if cardinals {
		mwvnAddCardinalCrossbars(&bufs.primary, &bufs.accent, roofTop+0.36, 0.34, false)
	}

	arrowY := mastTop - 0.03
	mwvnAddArrowPointer(&bufs.primary, &bufs.accent, arrowY, 0.42, headingRad, false)
	mwvnAddRoosterCrest(&bufs.primary, &bufs.accent, arrowY, headingRad, 0.82, rng.rangeF(-0.015, 0.02))
}

func mwvnBuildWitch(bufs *mwvnBuffers, rng *mwvnRNG, headingRad float64, cardinals bool) {
	mastBase := mwvnAddRidgeSaddle(&bufs.mount, &bufs.accent, 0.46, 0.32, 0.19, true)
	mwvnAddBox(&bufs.roof, mwvnV3(0, 0.012, 0), 0.24, 0.012, 0.17, 0)

	mastTop := mastBase + 1.12
	mwvnAddCylinder(&bufs.primary, 0, 0, mastBase, mastTop, 0.021, 0.013, 10, true, true)
	mwvnAddSphere(&bufs.accent, mwvnV3(0, mastBase+0.28, 0), 0.050, 10, 14)
	mwvnAddSphere(&bufs.accent, mwvnV3(0, mastBase+0.82, 0), 0.036, 10, 12)

	if cardinals {
		mwvnAddCardinalCrossbars(&bufs.primary, &bufs.accent, mastBase+0.56, 0.42, true)
	}

	arrowY := mastTop - 0.04
	mwvnAddArrowPointer(&bufs.primary, &bufs.accent, arrowY, 0.54, headingRad, true)

	// Crescent moon accent framing the witch
	moonPts := [][2]float64{
		{0.16, 0.06},
		{0.28, 0.12},
		{0.34, 0.24},
		{0.32, 0.39},
		{0.22, 0.50},
		{0.10, 0.53},
		{0.20, 0.45},
		{0.25, 0.34},
		{0.25, 0.22},
		{0.19, 0.12},
	}
	mwvnAddExtrudedPolygon(&bufs.accent, moonPts, 0.010, arrowY, headingRad)

	// Broomstick shaft angled slightly upward toward +X
	b0 := mwvnRotY(mwvnV3(-0.34, arrowY+0.13, 0), headingRad)
	b1 := mwvnRotY(mwvnV3(+0.26, arrowY+0.25, 0), headingRad)
	mwvnAddTube(&bufs.primary, b0, b1, 0.011, 0.009, 8, true)

	// Vertical support stem from arrow to broom
	mwvnAddTube(&bufs.primary, mwvnV3(0, arrowY, 0), mwvnV3(0, arrowY+0.20, 0), 0.010, 0.010, 8, true)

	// Bristled broom tail
	bristles := [][2]float64{
		{-0.28, 0.14},
		{-0.46, 0.21},
		{-0.42, 0.13},
		{-0.47, 0.08},
		{-0.30, 0.11},
	}
	mwvnAddExtrudedPolygon(&bufs.primary, bristles, 0.013, arrowY, headingRad)

	// Flying witch silhouette (pointed hat, billowing cloak)
	hatTilt := rng.rangeF(-0.02, 0.02)
	witch := [][2]float64{
		{-0.16, 0.15},
		{0.08, 0.19},
		{0.12, 0.28},
		{0.15, 0.36}, // chin/nose
		{0.10, 0.39},
		{0.19, 0.41}, // hat brim front
		{0.08, 0.44},
		{-0.01 + hatTilt, 0.56}, // pointed hat tip
		{-0.03, 0.44},
		{-0.11, 0.42}, // hat brim back
		{-0.04, 0.39},
		{-0.12, 0.31}, // flowing cape
		{-0.26, 0.26},
		{-0.19, 0.20},
	}
	mwvnAddExtrudedPolygon(&bufs.primary, witch, 0.015, arrowY, headingRad)
}
