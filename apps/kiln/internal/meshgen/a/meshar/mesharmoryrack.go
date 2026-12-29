package meshar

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
	marmDefaultPreset  = "medieval"
	marmDefaultScale   = 1.0
	marmDefaultSlots   = 5
	marmDefaultShields = true
	marmDefaultSeed    = int64(1)

	marmMinSlots      = 3
	marmMaxSlots      = 8
	marmEmissiveScale = float32(2.6)
)

var MesharmoryrackCommand = &clikit.Command{
	Name:    "mesharmoryrack",
	Summary: "Generate procedural armory weapon rack, armor stand, tactical gun locker, samurai dojo stand, heraldic wall plaque, and sci-fi armory bay GLBs (medieval, armorstand, tactical, samurai, wall, scifi)",
	Define:  marmDefine,
}

type marmReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	Slots       int        `json:"slots"`
	Shields     bool       `json:"shields"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Materials   int        `json:"materials"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type marmResult struct {
	clikit.Result
	marmReport
}

type marmOptions struct {
	preset  string
	scale   float64
	slots   int
	shields bool
	finish  string
	seed    int64
}

func marmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		slots   int
		shields bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", marmDefaultPreset, "armory rack `style`: medieval, armorstand, tactical, samurai, wall, or scifi; kiln gen mesh armorstand is the full version of armorstand and kiln gen mesh weaponlocker of tactical")
	fs.Float64Var(&scale, "scale", marmDefaultScale, "uniform overall `scale` multiplier (> 0)")
	fs.IntVar(&slots, "slots", marmDefaultSlots, "number of weapon display `slots` (3..8)")
	fs.BoolVar(&shields, "shields", marmDefaultShields, "include shields, helmets, or secondary armor gear on the rack")
	fs.StringVar(&finish, "finish", "", "rack material `finish`: oak, iron, tactical, lacquer, or scifi (empty selects style default)")
	fs.Int64Var(&seed, "seed", marmDefaultSeed, "deterministic PRNG `seed` for weapon and accessory variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh armoryrack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh armoryrack needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		switch presetNorm {
		case "medieval", "armorstand", "tactical", "samurai", "wall", "scifi":
		default:
			return clikit.Usagef("-style must be medieval, armorstand, tactical, samurai, wall, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if slots < marmMinSlots || slots > marmMaxSlots {
			return clikit.Usagef("-slots must be in [%d, %d], got %d", marmMinSlots, marmMaxSlots, slots)
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		if finishNorm == "" {
			finishNorm = marmDefaultFinishForPreset(presetNorm)
		}
		switch finishNorm {
		case "oak", "iron", "tactical", "lacquer", "scifi":
		default:
			return clikit.Usagef("-finish must be oak, iron, tactical, lacquer, or scifi, got %q", finish)
		}

		opts := marmOptions{
			preset:  presetNorm,
			scale:   scale,
			slots:   slots,
			shields: shields,
			finish:  finishNorm,
			seed:    seed,
		}

		rep, err := marmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := marmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "mesharmoryrack"},
			marmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, slots=%d, shields=%t, scale=%.3g, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Slots, rep.Shields, rep.Scale,
				rep.Vertices, rep.Triangles, rep.Materials)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func marmDefaultFinishForPreset(preset string) string {
	switch preset {
	case "armorstand":
		return "iron"
	case "tactical":
		return "tactical"
	case "samurai":
		return "lacquer"
	case "scifi":
		return "scifi"
	default:
		return "oak"
	}
}

type marmVec3 struct {
	x, y, z float64
}

func (v marmVec3) add(o marmVec3) marmVec3 { return marmVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v marmVec3) sub(o marmVec3) marmVec3 { return marmVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v marmVec3) scale(s float64) marmVec3 {
	return marmVec3{v.x * s, v.y * s, v.z * s}
}
func (v marmVec3) dot(o marmVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v marmVec3) cross(o marmVec3) marmVec3 {
	return marmVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v marmVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v marmVec3) norm() marmVec3 {
	l := v.len()
	if l <= 1e-12 {
		return marmVec3{0, 1, 0}
	}
	return marmVec3{v.x / l, v.y / l, v.z / l}
}

type marmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *marmSubmesh) addVertex(p, n marmVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *marmSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *marmSubmesh) addQuad(p0, p1, p2, p3, n marmVec3) {
	v0 := m.addVertex(p0, n, 0, 0)
	v1 := m.addVertex(p1, n, 1, 0)
	v2 := m.addVertex(p2, n, 1, 1)
	v3 := m.addVertex(p3, n, 0, 1)
	m.addTri(v0, v1, v2)
	m.addTri(v0, v2, v3)
}

type marmBuckets struct {
	frame   *marmSubmesh
	steel   *marmSubmesh
	leather *marmSubmesh
	shield  *marmSubmesh
	brass   *marmSubmesh
	glow    *marmSubmesh
}

type marmRNG struct {
	state uint64
}

func marmNewRNG(seed int64) *marmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &marmRNG{state: s}
}

func (r *marmRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *marmRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func (r *marmRNG) signed(amp float64) float64 {
	return (r.float64()*2.0 - 1.0) * amp
}

func marmSRGB(r, g, b float64) math3d.Vec4 {
	toLin := func(c float64) float32 {
		if c <= 0 {
			return 0
		}
		if c >= 1 {
			return 1
		}
		if c <= 0.04045 {
			return float32(c / 12.92)
		}
		return float32(math.Pow((c+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{X: toLin(r), Y: toLin(g), Z: toLin(b), W: 1.0}
}

func marmBuildMaterials(preset, finish string) (frame, steel, leather, shield, brass, glow scenemodel.Material) {
	// Frame finish determines rack structure material.
	switch finish {
	case "iron":
		frame = scenemodel.Material{
			Name:      "armory_frame_iron",
			BaseColor: marmSRGB(0.20, 0.21, 0.23),
			Roughness: 0.48,
			Metallic:  0.84,
		}
	case "tactical":
		frame = scenemodel.Material{
			Name:      "armory_frame_tactical",
			BaseColor: marmSRGB(0.22, 0.25, 0.19),
			Roughness: 0.56,
			Metallic:  0.62,
		}
	case "lacquer":
		frame = scenemodel.Material{
			Name:      "armory_frame_lacquer",
			BaseColor: marmSRGB(0.14, 0.07, 0.06),
			Roughness: 0.24,
			Metallic:  0.08,
		}
	case "scifi":
		frame = scenemodel.Material{
			Name:      "armory_frame_titanium",
			BaseColor: marmSRGB(0.46, 0.50, 0.55),
			Roughness: 0.30,
			Metallic:  0.86,
		}
	default: // oak
		frame = scenemodel.Material{
			Name:      "armory_frame_oak",
			BaseColor: marmSRGB(0.36, 0.23, 0.13),
			Roughness: 0.78,
			Metallic:  0.03,
		}
	}

	// Forged steel blades / gunmetal receivers / titanium plates.
	switch preset {
	case "tactical":
		steel = scenemodel.Material{
			Name:      "armory_gunmetal",
			BaseColor: marmSRGB(0.18, 0.19, 0.21),
			Roughness: 0.38,
			Metallic:  0.85,
		}
	case "scifi":
		steel = scenemodel.Material{
			Name:      "armory_alloy_steel",
			BaseColor: marmSRGB(0.68, 0.73, 0.78),
			Roughness: 0.22,
			Metallic:  0.92,
		}
	default:
		steel = scenemodel.Material{
			Name:        "armory_forged_steel",
			DoubleSided: true,
			BaseColor:   marmSRGB(0.76, 0.78, 0.81),
			Roughness:   0.24,
			Metallic:    0.90,
		}
	}

	// Leather grips, straps, wooden shafts, tactical polymer/fabric.
	switch preset {
	case "tactical":
		leather = scenemodel.Material{
			Name:      "armory_tactical_gear",
			BaseColor: marmSRGB(0.24, 0.22, 0.17),
			Roughness: 0.86,
			Metallic:  0.03,
		}
	case "scifi":
		leather = scenemodel.Material{
			Name:      "armory_composite_grip",
			BaseColor: marmSRGB(0.13, 0.15, 0.18),
			Roughness: 0.72,
			Metallic:  0.12,
		}
	default:
		leather = scenemodel.Material{
			Name:      "armory_leather",
			BaseColor: marmSRGB(0.26, 0.15, 0.09),
			Roughness: 0.82,
			Metallic:  0.04,
		}
	}

	// Heraldic shields / painted armor panels / olive crates / sci-fi canisters.
	switch preset {
	case "tactical":
		shield = scenemodel.Material{
			Name:      "armory_olive_armor",
			BaseColor: marmSRGB(0.27, 0.32, 0.21),
			Roughness: 0.68,
			Metallic:  0.14,
		}
	case "samurai":
		shield = scenemodel.Material{
			Name:      "armory_crimson_lacquer",
			BaseColor: marmSRGB(0.56, 0.11, 0.10),
			Roughness: 0.30,
			Metallic:  0.12,
		}
	case "scifi":
		shield = scenemodel.Material{
			Name:      "armory_ceramic_shell",
			BaseColor: marmSRGB(0.24, 0.32, 0.40),
			Roughness: 0.34,
			Metallic:  0.48,
		}
	default:
		shield = scenemodel.Material{
			Name:      "armory_heraldic_shield",
			BaseColor: marmSRGB(0.52, 0.13, 0.14),
			Roughness: 0.52,
			Metallic:  0.12,
		}
	}

	// Brass / gold trim, guards, pommels, rivets, crests.
	brass = scenemodel.Material{
		Name:        "armory_brass_trim",
		DoubleSided: true,
		BaseColor:   marmSRGB(0.80, 0.62, 0.25),
		Roughness:   0.28,
		Metallic:    0.88,
	}

	// Emissive energy core / status strip for sci-fi armory.
	glowCol := marmSRGB(0.16, 0.82, 0.98)
	glow = scenemodel.Material{
		Name:      "armory_energy_glow",
		BaseColor: glowCol,
		Emissive: math3d.Vec3{
			X: glowCol.X * marmEmissiveScale,
			Y: glowCol.Y * marmEmissiveScale,
			Z: glowCol.Z * marmEmissiveScale,
		},
		Roughness: 0.18,
		Metallic:  0.05,
	}

	return frame, steel, leather, shield, brass, glow
}

func marmBuildModel(opts marmOptions) (*scenemodel.Built, marmReport, error) {
	b := marmBuckets{
		frame:   &marmSubmesh{},
		steel:   &marmSubmesh{},
		leather: &marmSubmesh{},
		shield:  &marmSubmesh{},
		brass:   &marmSubmesh{},
		glow:    &marmSubmesh{},
	}
	rng := marmNewRNG(opts.seed)

	switch opts.preset {
	case "medieval":
		marmBuildMedieval(opts, rng, b)
	case "armorstand":
		marmBuildArmorStand(opts, rng, b)
	case "tactical":
		marmBuildTactical(opts, rng, b)
	case "samurai":
		marmBuildSamurai(opts, rng, b)
	case "wall":
		marmBuildWall(opts, rng, b)
	case "scifi":
		marmBuildSciFi(opts, rng, b)
	default:
		return nil, marmReport{}, fmt.Errorf("gen mesh armoryrack: unsupported style %q", opts.preset)
	}

	allBuckets := []*marmSubmesh{b.frame, b.steel, b.leather, b.shield, b.brass, b.glow}

	// Apply uniform scale.
	if math.Abs(opts.scale-1.0) > 1e-9 {
		sc := float32(opts.scale)
		for _, sm := range allBuckets {
			for i := range sm.positions {
				sm.positions[i].X *= sc
				sm.positions[i].Y *= sc
				sm.positions[i].Z *= sc
			}
		}
	}

	// Ground all submeshes cleanly so boundsMin.Y == 0.
	minY := math.Inf(1)
	for _, sm := range allBuckets {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range allBuckets {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	frameMat, steelMat, leatherMat, shieldMat, brassMat, glowMat := marmBuildMaterials(opts.preset, opts.finish)
	type marmSlot struct {
		mesh *marmSubmesh
		mat  scenemodel.Material
		emis bool
	}
	slots := []marmSlot{
		{b.frame, frameMat, false},
		{b.steel, steelMat, false},
		{b.leather, leatherMat, false},
		{b.shield, shieldMat, false},
		{b.brass, brassMat, false},
		{b.glow, glowMat, true},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		if sl.emis {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("armory_rack")
	if err := root.AddChild(node); err != nil {
		return nil, marmReport{}, fmt.Errorf("gen mesh armoryrack: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"armory_rack": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "armory_rack",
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

	rep := marmReport{
		Preset:      opts.preset,
		Finish:      opts.finish,
		Scale:       opts.scale,
		Slots:       opts.slots,
		Shields:     opts.shields,
		Seed:        opts.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   marmCleanVec3(bMin),
		BoundsMax:   marmCleanVec3(bMax),
	}
	return built, rep, nil
}

func marmWriteGLB(outPath string, opts marmOptions) (marmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return marmReport{}, errors.New("gen mesh armoryrack: output path is required")
	}
	built, rep, err := marmBuildModel(opts)
	if err != nil {
		return marmReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return marmReport{}, fmt.Errorf("gen mesh armoryrack: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return marmReport{}, fmt.Errorf("gen mesh armoryrack: mkdir: %w", err)
	}
	if err := marmWriteFileAtomic(outPath, glbBytes); err != nil {
		return marmReport{}, fmt.Errorf("gen mesh armoryrack: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func marmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mesharmoryrack-*.tmp")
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

func marmCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func marmCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{marmCleanZero(v[0]), marmCleanZero(v[1]), marmCleanZero(v[2])}
}

// ============================================================================
// Geometry Primitives
// ============================================================================

func marmAddBox(sm *marmSubmesh, center, size marmVec3) {
	marmAddOrientedBox(sm, center, marmVec3{1, 0, 0}, marmVec3{0, 1, 0}, marmVec3{0, 0, 1}, size)
}

func marmAddOrientedBox(sm *marmSubmesh, center, ax, ay, az, size marmVec3) {
	hx := ax.norm().scale(size.x * 0.5)
	hy := ay.norm().scale(size.y * 0.5)
	hz := az.norm().scale(size.z * 0.5)
	nx := ax.norm()
	ny := ay.norm()
	nz := az.norm()

	c := func(sx, sy, sz float64) marmVec3 {
		return center.add(hx.scale(sx)).add(hy.scale(sy)).add(hz.scale(sz))
	}

	// +Z front
	sm.addQuad(c(-1, -1, 1), c(1, -1, 1), c(1, 1, 1), c(-1, 1, 1), nz)
	// -Z back
	sm.addQuad(c(1, -1, -1), c(-1, -1, -1), c(-1, 1, -1), c(1, 1, -1), nz.scale(-1))
	// +X right
	sm.addQuad(c(1, -1, 1), c(1, -1, -1), c(1, 1, -1), c(1, 1, 1), nx)
	// -X left
	sm.addQuad(c(-1, -1, -1), c(-1, -1, 1), c(-1, 1, 1), c(-1, 1, -1), nx.scale(-1))
	// +Y top
	sm.addQuad(c(-1, 1, 1), c(1, 1, 1), c(1, 1, -1), c(-1, 1, -1), ny)
	// -Y bottom
	sm.addQuad(c(-1, -1, -1), c(1, -1, -1), c(1, -1, 1), c(-1, -1, 1), ny.scale(-1))
}

func marmOrthoBasis(dir marmVec3) (u, v marmVec3) {
	d := dir.norm()
	ref := marmVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = marmVec3{1, 0, 0}
	}
	u = ref.cross(d).norm()
	v = d.cross(u).norm()
	return u, v
}

func marmAddCylinder(sm *marmSubmesh, p0, p1 marmVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length <= 1e-8 {
		return
	}
	dir := axis.scale(1.0 / length)
	u, v := marmOrthoBasis(dir)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		n := radial.add(dir.scale(slope)).norm()
		ring0[i] = sm.addVertex(p0.add(radial.scale(r0)), n, t, 0)
		ring1[i] = sm.addVertex(p1.add(radial.scale(r1)), n, t, 1)
	}
	for i := 0; i < segs; i++ {
		sm.addTri(ring0[i], ring0[i+1], ring1[i+1])
		sm.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := dir.scale(-1)
		cIdx := sm.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capVerts[i] = sm.addVertex(p0.add(radial.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(cIdx, capVerts[(i+1)%segs], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-7 {
		n1 := dir
		cIdx := sm.addVertex(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capVerts[i] = sm.addVertex(p1.add(radial.scale(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(cIdx, capVerts[i], capVerts[(i+1)%segs])
		}
	}
}

func marmAddSphere(sm *marmSubmesh, center marmVec3, rx, ry, rz float64, rings, segs int) {
	if rings < 3 {
		rings = 3
	}
	if segs < 4 {
		segs = 4
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		vf := float64(r) / float64(rings)
		phi := vf * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uf := float64(s) / float64(segs)
			theta := uf * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			p := marmVec3{center.x + rx*dx, center.y + ry*dy, center.z + rz*dz}
			n := marmVec3{dx / math.Max(rx, 1e-6), dy / math.Max(ry, 1e-6), dz / math.Max(rz, 1e-6)}.norm()
			row[s] = sm.addVertex(p, n, uf, vf)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r+1][s]
			c := grid[r+1][s+1]
			d := grid[r][s+1]
			if r > 0 {
				sm.addTri(a, d, b)
			}
			if r < rings-1 {
				sm.addTri(b, d, c)
			}
		}
	}
}

func marmAddTorus(sm *marmSubmesh, center, normal marmVec3, majorR, minorR float64, segs, tubeSegs int) {
	if segs < 6 {
		segs = 6
	}
	if tubeSegs < 4 {
		tubeSegs = 4
	}
	n := normal.norm()
	u, v := marmOrthoBasis(n)
	grid := make([][]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uf := float64(i) / float64(segs)
		a := uf * 2.0 * math.Pi
		radial := u.scale(math.Cos(a)).add(v.scale(math.Sin(a)))
		ringCenter := center.add(radial.scale(majorR))
		row := make([]uint32, tubeSegs+1)
		for j := 0; j <= tubeSegs; j++ {
			vf := float64(j) / float64(tubeSegs)
			b := vf * 2.0 * math.Pi
			out := radial.scale(math.Cos(b)).add(n.scale(math.Sin(b)))
			p := ringCenter.add(out.scale(minorR))
			row[j] = sm.addVertex(p, out, uf, vf)
		}
		grid[i] = row
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			sm.addTri(a, b, c)
			sm.addTri(a, c, d)
		}
	}
}

// marmAddBlade creates a tapered diamond-section double-edged blade with a pointed tip.
func marmAddBlade(sm *marmSubmesh, base, dir, widthVec, thickVec marmVec3, length, baseW, tipW, thickness float64) {
	d := dir.norm()
	w := widthVec.norm()
	t := thickVec.norm()
	midLen := length * 0.80

	bL := base.add(w.scale(-baseW * 0.5))
	bR := base.add(w.scale(baseW * 0.5))
	bF := base.add(t.scale(thickness * 0.5))
	bB := base.add(t.scale(-thickness * 0.5))

	mCenter := base.add(d.scale(midLen))
	mL := mCenter.add(w.scale(-tipW * 0.5))
	mR := mCenter.add(w.scale(tipW * 0.5))
	mF := mCenter.add(t.scale(thickness * 0.38))
	mB := mCenter.add(t.scale(-thickness * 0.38))

	tip := base.add(d.scale(length))

	addTriFlat := func(p0, p1, p2 marmVec3) {
		n := p1.sub(p0).cross(p2.sub(p0)).norm()
		i0 := sm.addVertex(p0, n, 0, 0)
		i1 := sm.addVertex(p1, n, 1, 0)
		i2 := sm.addVertex(p2, n, 0.5, 1)
		sm.addTri(i0, i1, i2)
	}
	addQuadFlat := func(p0, p1, p2, p3 marmVec3) {
		n := p1.sub(p0).cross(p2.sub(p0)).norm()
		sm.addQuad(p0, p1, p2, p3, n)
	}

	// Main tapered diamond shaft (4 faces)
	addQuadFlat(bL, bF, mF, mL)
	addQuadFlat(bF, bR, mR, mF)
	addQuadFlat(bR, bB, mB, mR)
	addQuadFlat(bB, bL, mL, mB)

	// Pointed tip (4 triangles)
	addTriFlat(mL, mF, tip)
	addTriFlat(mF, mR, tip)
	addTriFlat(mR, mB, tip)
	addTriFlat(mB, mL, tip)

	// Base cap
	addTriFlat(bL, bB, bF)
	addTriFlat(bF, bB, bR)
}

// marmAddHeaterShield builds a classic medieval heraldic heater shield with raised brass rim and boss.
func marmAddHeaterShield(b marmBuckets, center, right, up, forward marmVec3, width, height, thickness float64) {
	r := right.norm()
	u := up.norm()
	f := forward.norm()

	// Outline of heater shield in normalized (x, y) coordinates.
	type pt2 struct{ x, y float64 }
	profile := []pt2{
		{-0.50, 0.50},
		{0.50, 0.50},
		{0.48, 0.14},
		{0.34, -0.22},
		{0.00, -0.50},
		{-0.34, -0.22},
		{-0.48, 0.14},
	}

	nPts := len(profile)
	frontPts := make([]marmVec3, nPts)
	backPts := make([]marmVec3, nPts)
	for i, p := range profile {
		// Gentle horizontal curvature so the shield reads as bowed armor.
		bow := (1.0 - (p.x*2.0)*(p.x*2.0)) * thickness * 1.4
		base := center.add(r.scale(p.x * width)).add(u.scale(p.y * height))
		frontPts[i] = base.add(f.scale(thickness*0.5 + bow))
		backPts[i] = base.add(f.scale(-thickness*0.5 + bow*0.45))
	}

	frontCenter := center.add(f.scale(thickness*0.5 + thickness*1.45))
	backCenter := center.add(f.scale(-thickness*0.5 + thickness*0.65))

	// Front heraldic face
	fcIdx := b.shield.addVertex(frontCenter, f, 0.5, 0.5)
	for i := 0; i < nPts; i++ {
		j := (i + 1) % nPts
		v0 := b.shield.addVertex(frontPts[i], f, profile[i].x+0.5, profile[i].y+0.5)
		v1 := b.shield.addVertex(frontPts[j], f, profile[j].x+0.5, profile[j].y+0.5)
		b.shield.addTri(fcIdx, v1, v0)
	}
	// Back wood/leather face
	bcIdx := b.leather.addVertex(backCenter, f.scale(-1), 0.5, 0.5)
	for i := 0; i < nPts; i++ {
		j := (i + 1) % nPts
		v0 := b.leather.addVertex(backPts[i], f.scale(-1), profile[i].x+0.5, profile[i].y+0.5)
		v1 := b.leather.addVertex(backPts[j], f.scale(-1), profile[j].x+0.5, profile[j].y+0.5)
		b.leather.addTri(bcIdx, v0, v1)
	}
	// Perimeter edge & brass rim
	for i := 0; i < nPts; i++ {
		j := (i + 1) % nPts
		edge := frontPts[j].sub(frontPts[i])
		outN := f.cross(edge).norm() // the outline runs clockwise seen from the front
		b.brass.addQuad(backPts[j], backPts[i], frontPts[i], frontPts[j], outN)
		marmAddCylinder(b.brass, frontPts[i], frontPts[j], thickness*0.45, thickness*0.45, 6, true, true)
	}

	// Central metallic shield boss + heraldic cross bar.
	bossCenter := center.add(u.scale(height * 0.06)).add(f.scale(thickness*0.5 + thickness*1.45))
	marmAddSphere(b.brass, bossCenter, width*0.13, width*0.13, thickness*1.2, 6, 10)
	marmAddOrientedBox(b.brass, bossCenter.add(f.scale(-thickness*0.2)), r, u, f, marmVec3{width * 0.62, height * 0.05, thickness * 0.5})
	marmAddOrientedBox(b.brass, bossCenter.add(f.scale(-thickness*0.2)), r, u, f, marmVec3{width * 0.06, height * 0.55, thickness * 0.5})
}

// ============================================================================
// Shared Weapon Helpers
// ============================================================================

func marmAddLongsword(b marmBuckets, pommelPos, dir, widthVec marmVec3, totalLen float64) {
	d := dir.norm()
	w := widthVec.norm()
	t := d.cross(w).norm()

	gripLen := totalLen * 0.20
	bladeLen := totalLen * 0.78

	// Brass pommel
	marmAddSphere(b.brass, pommelPos, 0.026, 0.030, 0.026, 6, 10)
	// Leather grip
	guardPos := pommelPos.add(d.scale(gripLen))
	marmAddCylinder(b.leather, pommelPos.add(d.scale(0.02)), guardPos, 0.016, 0.018, 8, true, true)
	// Brass crossguard
	marmAddOrientedBox(b.brass, guardPos, w, d, t, marmVec3{0.22, 0.024, 0.028})
	marmAddSphere(b.brass, guardPos.add(w.scale(-0.11)), 0.016, 0.016, 0.016, 5, 8)
	marmAddSphere(b.brass, guardPos.add(w.scale(0.11)), 0.016, 0.016, 0.016, 5, 8)
	// Steel blade
	marmAddBlade(b.steel, guardPos.add(d.scale(0.012)), d, w, t, bladeLen, 0.056, 0.026, 0.014)
}

func marmAddHalberd(b marmBuckets, basePos, dir marmVec3, totalLen float64) {
	d := dir.norm()
	w, t := marmOrthoBasis(d)
	shaftLen := totalLen * 0.78
	headBase := basePos.add(d.scale(shaftLen))

	// Butt ferrule + long shaft + brass head collar
	marmAddCylinder(b.brass, basePos, basePos.add(d.scale(0.07)), 0.016, 0.020, 8, true, true)
	marmAddCylinder(b.leather, basePos.add(d.scale(0.06)), headBase, 0.018, 0.019, 8, true, true)
	marmAddCylinder(b.brass, headBase.add(d.scale(-0.04)), headBase.add(d.scale(0.06)), 0.024, 0.024, 8, true, true)

	// Top spear spike
	marmAddBlade(b.steel, headBase.add(d.scale(0.05)), d, w, t, totalLen*0.24, 0.046, 0.016, 0.015)
	// Crescent axe blade on +w side
	axeCenter := headBase.add(w.scale(0.095)).add(d.scale(-0.02))
	marmAddOrientedBox(b.steel, axeCenter, w, d, t, marmVec3{0.16, 0.21, 0.014})
	// Rear armor-piercing fluke on -w side
	flukeBase := headBase.add(w.scale(-0.02)).add(d.scale(0.01))
	marmAddBlade(b.steel, flukeBase, w.scale(-1).add(d.scale(-0.22)).norm(), d, t, 0.13, 0.042, 0.012, 0.014)
}

func marmAddBattleAxe(b marmBuckets, basePos, dir marmVec3, totalLen float64) {
	d := dir.norm()
	w, t := marmOrthoBasis(d)
	headPos := basePos.add(d.scale(totalLen * 0.84))

	marmAddCylinder(b.brass, basePos, basePos.add(d.scale(0.05)), 0.017, 0.020, 8, true, true)
	marmAddCylinder(b.leather, basePos.add(d.scale(0.04)), basePos.add(d.scale(totalLen*0.95)), 0.018, 0.020, 8, true, true)
	marmAddCylinder(b.brass, headPos.add(d.scale(-0.05)), headPos.add(d.scale(0.05)), 0.026, 0.026, 8, true, true)

	// Double-bearded steel axe heads
	marmAddOrientedBox(b.steel, headPos.add(w.scale(0.09)), w, d, t, marmVec3{0.15, 0.19, 0.018})
	marmAddOrientedBox(b.steel, headPos.add(w.scale(-0.09)), w, d, t, marmVec3{0.15, 0.19, 0.018})
	// Top spike
	marmAddBlade(b.steel, basePos.add(d.scale(totalLen*0.93)), d, w, t, 0.11, 0.032, 0.010, 0.012)
}

func marmAddGreatHelm(b marmBuckets, center marmVec3, scale float64) {
	// Flat-topped cylindrical great-helm with domed crown & brass cross-visor trim.
	marmAddCylinder(b.steel,
		center.add(marmVec3{0, -0.14 * scale, 0}),
		center.add(marmVec3{0, 0.14 * scale, 0}),
		0.135*scale, 0.128*scale, 16, true, true)
	marmAddSphere(b.steel, center.add(marmVec3{0, 0.13 * scale, 0}), 0.128*scale, 0.055*scale, 0.128*scale, 6, 14)
	// Brass vertical nasal bar & horizontal brow/ocular reinforcement
	marmAddBox(b.brass, center.add(marmVec3{0, 0.01 * scale, 0.130 * scale}), marmVec3{0.026 * scale, 0.26 * scale, 0.016 * scale})
	marmAddBox(b.brass, center.add(marmVec3{0, 0.04 * scale, 0.126 * scale}), marmVec3{0.24 * scale, 0.024 * scale, 0.022 * scale})
	marmAddTorus(b.brass, center.add(marmVec3{0, -0.135 * scale, 0}), marmVec3{0, 1, 0}, 0.136*scale, 0.012*scale, 16, 6)
}

// ============================================================================
// Preset 1: Medieval Castle Barracks Weapon Rack
// ============================================================================

func marmBuildMedieval(opts marmOptions, rng *marmRNG, b marmBuckets) {
	rackW := 0.32*float64(opts.slots) + 0.44
	halfW := rackW * 0.5
	rackH := 1.62
	baseD := 0.58

	// Twin heavy oak A-frame end trestles.
	for _, side := range []float64{-1, 1} {
		x := side * (halfW - 0.07)
		// Ground skid foot
		marmAddBox(b.frame, marmVec3{x, 0.045, 0}, marmVec3{0.10, 0.09, baseD})
		// Front and rear angled A-frame legs meeting near top cap
		fBot := marmVec3{x, 0.08, baseD * 0.40}
		rBot := marmVec3{x, 0.08, -baseD * 0.40}
		topP := marmVec3{x, rackH - 0.06, 0}
		fDir := topP.sub(fBot).norm()
		rDir := topP.sub(rBot).norm()
		fLen := topP.sub(fBot).len()
		rLen := topP.sub(rBot).len()
		marmAddOrientedBox(b.frame, fBot.add(topP).scale(0.5), marmVec3{1, 0, 0}, fDir, marmVec3{1, 0, 0}.cross(fDir), marmVec3{0.085, fLen, 0.075})
		marmAddOrientedBox(b.frame, rBot.add(topP).scale(0.5), marmVec3{1, 0, 0}, rDir, marmVec3{1, 0, 0}.cross(rDir), marmVec3{0.085, rLen, 0.075})
		// Mid horizontal tie-beam and top mortise finial block
		marmAddBox(b.frame, marmVec3{x, rackH * 0.48, 0}, marmVec3{0.09, 0.07, baseD * 0.52})
		marmAddBox(b.frame, marmVec3{x, rackH - 0.03, 0}, marmVec3{0.11, 0.09, 0.14})
		// Brass reinforcement brackets & rivets
		marmAddBox(b.brass, marmVec3{x, 0.09, baseD * 0.36}, marmVec3{0.105, 0.04, 0.06})
		marmAddBox(b.brass, marmVec3{x, 0.09, -baseD * 0.36}, marmVec3{0.105, 0.04, 0.06})
		marmAddBox(b.brass, marmVec3{x, rackH - 0.03, 0}, marmVec3{0.118, 0.03, 0.15})
	}

	// Horizontal structural rails: lower butt trough, mid shield rail, upper notched weapon rest, top ridge beam.
	innerW := rackW - 0.14
	marmAddBox(b.frame, marmVec3{0, 0.10, 0.02}, marmVec3{innerW, 0.06, 0.24})
	marmAddBox(b.frame, marmVec3{0, 0.14, 0.13}, marmVec3{innerW, 0.06, 0.04})
	marmAddBox(b.frame, marmVec3{0, 0.14, -0.09}, marmVec3{innerW, 0.06, 0.04})
	marmAddBox(b.frame, marmVec3{0, 0.96, -0.06}, marmVec3{innerW, 0.08, 0.09})
	marmAddBox(b.frame, marmVec3{0, rackH - 0.07, 0}, marmVec3{innerW + 0.08, 0.07, 0.09})

	// Weapon divider pegs along the upper rest rail.
	span := innerW - 0.22
	for i := 0; i <= opts.slots; i++ {
		t := float64(i) / float64(opts.slots)
		px := -span*0.5 + t*span
		marmAddBox(b.frame, marmVec3{px, 0.96, 0.02}, marmVec3{0.028, 0.065, 0.10})
		marmAddSphere(b.brass, marmVec3{px, 0.96, 0.07}, 0.012, 0.012, 0.012, 4, 6)
	}

	// Stock the weapon slots with alternating longswords, halberds, and battle-axes.
	for i := 0; i < opts.slots; i++ {
		t := (float64(i) + 0.5) / float64(opts.slots)
		wx := -span*0.5 + t*span + rng.signed(0.012)
		tilt := -0.08 + rng.signed(0.025)
		dir := marmVec3{rng.signed(0.018), 1.0, tilt}.norm()
		base := marmVec3{wx, 0.13, 0.04}

		switch i % 3 {
		case 0:
			// Upright longsword resting pommel-up or blade-up (blade-up reads best in silhouettes)
			marmAddLongsword(b, base.add(marmVec3{0, 0.03, 0}), dir, marmVec3{1, 0, 0}, 1.32+rng.signed(0.06))
		case 1:
			marmAddHalberd(b, base, dir, 2.02+rng.signed(0.08))
		default:
			marmAddBattleAxe(b, base, dir, 1.48+rng.signed(0.06))
		}
	}

	// Optional leaning heater shields on the front lower rail + great-helm on one finial.
	if opts.shields {
		shieldCount := 2
		if opts.slots >= 6 {
			shieldCount = 3
		}
		for i := 0; i < shieldCount; i++ {
			t := (float64(i) + 0.5) / float64(shieldCount)
			sx := -span*0.42 + t*(span*0.84)
			tiltFwd := marmVec3{0, 0.24, 1.0}.norm()
			tiltUp := marmVec3{0, 1.0, -0.24}.norm()
			marmAddHeaterShield(b, marmVec3{sx, 0.44, 0.29}, marmVec3{1, 0, 0}, tiltUp, tiltFwd, 0.46, 0.62, 0.026)
		}
		marmAddGreatHelm(b, marmVec3{halfW - 0.07, rackH + 0.12, 0}, 0.92)
	}
}

// ============================================================================
// Preset 2: Knight Armor Mannequin T-Stand
// ============================================================================

func marmBuildArmorStand(opts marmOptions, rng *marmRNG, b marmBuckets) {
	// Weighted octagonal/cruciform oak+iron pedestal base.
	marmAddCylinder(b.frame, marmVec3{0, 0, 0}, marmVec3{0, 0.06, 0}, 0.46, 0.42, 8, true, true)
	marmAddCylinder(b.frame, marmVec3{0, 0.06, 0}, marmVec3{0, 0.12, 0}, 0.34, 0.28, 8, true, true)
	marmAddBox(b.frame, marmVec3{0, 0.05, 0}, marmVec3{0.82, 0.07, 0.14})
	marmAddBox(b.frame, marmVec3{0, 0.05, 0}, marmVec3{0.14, 0.07, 0.82})
	marmAddTorus(b.brass, marmVec3{0, 0.12, 0}, marmVec3{0, 1, 0}, 0.28, 0.014, 16, 6)

	// Central vertical stand post + T-bar shoulder crossbeam.
	marmAddCylinder(b.frame, marmVec3{0, 0.12, 0}, marmVec3{0, 1.66, 0}, 0.048, 0.042, 12, true, true)
	marmAddCylinder(b.frame, marmVec3{-0.42, 1.44, 0}, marmVec3{0.42, 1.44, 0}, 0.032, 0.032, 10, true, true)
	marmAddSphere(b.brass, marmVec3{-0.43, 1.44, 0}, 0.040, 0.040, 0.040, 6, 8)
	marmAddSphere(b.brass, marmVec3{0.43, 1.44, 0}, 0.040, 0.040, 0.040, 6, 8)

	// Sculpted steel cuirass (breastplate + backplate + central keel ridge).
	marmAddSphere(b.steel, marmVec3{0, 1.24, 0.02}, 0.24, 0.27, 0.17, 10, 16)
	marmAddCylinder(b.steel, marmVec3{0, 0.94, 0}, marmVec3{0, 1.18, 0}, 0.19, 0.23, 16, true, true)
	// Breastplate central ridge & gorget collar
	marmAddBox(b.brass, marmVec3{0, 1.24, 0.185}, marmVec3{0.024, 0.34, 0.022})
	marmAddTorus(b.steel, marmVec3{0, 1.50, 0}, marmVec3{0, 1, 0}, 0.125, 0.028, 16, 8)
	marmAddTorus(b.brass, marmVec3{0, 1.50, 0}, marmVec3{0, 1, 0}, 0.132, 0.010, 16, 6)

	// Layered fauld waist lames + leather waist belt & brass buckle.
	for i := 0; i < 3; i++ {
		y := 0.89 - float64(i)*0.065
		r := 0.20 + float64(i)*0.022
		marmAddCylinder(b.steel, marmVec3{0, y - 0.055, 0}, marmVec3{0, y, 0}, r+0.012, r, 16, false, false)
	}
	marmAddCylinder(b.leather, marmVec3{0, 0.91, 0}, marmVec3{0, 0.97, 0}, 0.205, 0.205, 16, true, true)
	marmAddBox(b.brass, marmVec3{0, 0.94, 0.21}, marmVec3{0.075, 0.065, 0.024})

	// Left and right layered steel pauldrons + hanging vambraces.
	for _, side := range []float64{-1, 1} {
		sx := side * 0.29
		marmAddSphere(b.steel, marmVec3{sx, 1.44, 0}, 0.13, 0.10, 0.13, 8, 12)
		marmAddSphere(b.steel, marmVec3{sx + side*0.03, 1.35, 0}, 0.11, 0.075, 0.11, 6, 12)
		marmAddTorus(b.brass, marmVec3{sx, 1.44, 0}, marmVec3{side, 0.3, 0}.norm(), 0.12, 0.010, 12, 6)
		// Arm rerebrace & elbow couter
		marmAddCylinder(b.steel, marmVec3{sx + side*0.04, 1.04, 0}, marmVec3{sx + side*0.02, 1.34, 0}, 0.058, 0.072, 10, true, true)
		marmAddSphere(b.steel, marmVec3{sx + side*0.04, 1.02, 0.02}, 0.068, 0.068, 0.072, 6, 10)
		// Leather shoulder straps
		marmAddBox(b.leather, marmVec3{side * 0.14, 1.46, 0.05}, marmVec3{0.045, 0.03, 0.24})
	}

	// Great-helm crowned atop the T-stand finial.
	marmAddGreatHelm(b, marmVec3{0, 1.72, 0}, 1.05)

	// Rear weapon rack rail holding `slots` weapons behind the armor stand.
	rearW := 0.26*float64(opts.slots) + 0.30
	marmAddBox(b.frame, marmVec3{0, 0.10, -0.34}, marmVec3{rearW, 0.07, 0.14})
	marmAddBox(b.frame, marmVec3{0, 1.05, -0.34}, marmVec3{rearW, 0.06, 0.08})
	for _, side := range []float64{-1, 1} {
		marmAddBox(b.frame, marmVec3{side * (rearW*0.5 - 0.04), 0.58, -0.34}, marmVec3{0.06, 1.04, 0.07})
	}
	span := rearW - 0.24
	for i := 0; i < opts.slots; i++ {
		t := (float64(i) + 0.5) / float64(opts.slots)
		wx := -span*0.5 + t*span
		dir := marmVec3{rng.signed(0.02), 1.0, -0.04}.norm()
		base := marmVec3{wx, 0.14, -0.32}
		if i%2 == 0 {
			marmAddLongsword(b, base.add(marmVec3{0, 0.02, 0}), dir, marmVec3{1, 0, 0}, 1.38+rng.signed(0.05))
		} else {
			marmAddHalberd(b, base, dir, 1.96+rng.signed(0.06))
		}
	}

	// Optional heraldic heater shield leaning beside the mannequin base.
	if opts.shields {
		sFwd := marmVec3{-0.32, 0.18, 0.93}.norm()
		sRight := marmVec3{0.93, 0, 0.32}.norm()
		sUp := sFwd.cross(sRight).norm()
		marmAddHeaterShield(b, marmVec3{-0.46, 0.45, 0.24}, sRight, sUp, sFwd, 0.52, 0.72, 0.028)
	}
}

// ============================================================================
// Preset 3: Tactical Military Rifle & Vest Gun-Locker
// ============================================================================

func marmAddTacticalRifle(b marmBuckets, buttPos marmVec3, rng *marmRNG) {
	// Buttstock resting on bottom grid, barrel pointing straight up (+Y).
	x, y, z := buttPos.x, buttPos.y, buttPos.z
	// Buttstock + buffer tube
	marmAddBox(b.leather, marmVec3{x, y + 0.10, z - 0.01}, marmVec3{0.042, 0.20, 0.11})
	marmAddCylinder(b.steel, marmVec3{x, y + 0.18, z}, marmVec3{x, y + 0.32, z}, 0.017, 0.017, 8, true, true)
	// Lower & upper receiver
	marmAddBox(b.steel, marmVec3{x, y + 0.44, z + 0.01}, marmVec3{0.044, 0.24, 0.082})
	// Angled pistol grip
	marmAddOrientedBox(b.leather, marmVec3{x, y + 0.34, z - 0.055},
		marmVec3{1, 0, 0}, marmVec3{0, 0.88, -0.47}.norm(), marmVec3{0, 0.47, 0.88}.norm(),
		marmVec3{0.032, 0.11, 0.040})
	// Curved/angled box magazine protruding forward (+Z)
	marmAddOrientedBox(b.leather, marmVec3{x, y + 0.48, z + 0.095},
		marmVec3{1, 0, 0}, marmVec3{0, 0.25, 0.97}.norm(), marmVec3{0, -0.97, 0.25}.norm(),
		marmVec3{0.028, 0.16, 0.058})
	// Top optic scope on rail
	marmAddCylinder(b.steel, marmVec3{x, y + 0.39, z + 0.068}, marmVec3{x, y + 0.54, z + 0.068}, 0.019, 0.021, 10, true, true)
	// Quad-rail handguard
	marmAddBox(b.frame, marmVec3{x, y + 0.72, z + 0.01}, marmVec3{0.048, 0.32, 0.056})
	// Steel barrel + flash hider
	barrelTop := y + 1.06 + rng.signed(0.03)
	marmAddCylinder(b.steel, marmVec3{x, y + 0.86, z + 0.01}, marmVec3{x, barrelTop, z + 0.01}, 0.012, 0.011, 8, true, true)
	marmAddCylinder(b.brass, marmVec3{x, barrelTop - 0.04, z + 0.01}, marmVec3{x, barrelTop + 0.02, z + 0.01}, 0.015, 0.015, 8, true, true)
}

func marmBuildTactical(opts marmOptions, rng *marmRNG, b marmBuckets) {
	rackW := 0.24*float64(opts.slots) + 0.48
	rackH := 1.94
	rackD := 0.56

	// Heavy steel open-front military gun-locker cabinet.
	marmAddBox(b.frame, marmVec3{0, 0.04, 0}, marmVec3{rackW, 0.08, rackD})                        // Base plinth
	marmAddBox(b.frame, marmVec3{0, rackH - 0.03, 0}, marmVec3{rackW, 0.06, rackD})                // Top lid
	marmAddBox(b.frame, marmVec3{0, rackH * 0.5, -rackD*0.5 + 0.02}, marmVec3{rackW, rackH, 0.04}) // Backplate
	for _, side := range []float64{-1, 1} {
		marmAddBox(b.frame, marmVec3{side * (rackW*0.5 - 0.025), rackH * 0.5, 0}, marmVec3{0.05, rackH, rackD})
	}

	// Internal rifle bay divider shelf & upper gear shelf.
	gearShelfY := 1.42
	marmAddBox(b.frame, marmVec3{0, gearShelfY, 0.01}, marmVec3{rackW - 0.08, 0.04, rackD - 0.06})
	// Barrel rest rail + security locking bar with brass padlock
	marmAddBox(b.frame, marmVec3{0, 0.98, -0.06}, marmVec3{rackW - 0.08, 0.05, 0.08})
	marmAddCylinder(b.steel, marmVec3{-rackW*0.5 + 0.04, 0.72, rackD*0.5 - 0.05}, marmVec3{rackW*0.5 - 0.04, 0.72, rackD*0.5 - 0.05}, 0.014, 0.014, 8, true, true)
	marmAddBox(b.brass, marmVec3{rackW*0.5 - 0.06, 0.69, rackD*0.5 - 0.04}, marmVec3{0.05, 0.07, 0.03})

	// Butt-stock divider ribs and upright rifles across `slots`.
	innerW := rackW - 0.18
	for i := 0; i <= opts.slots; i++ {
		t := float64(i) / float64(opts.slots)
		px := -innerW*0.5 + t*innerW
		marmAddBox(b.frame, marmVec3{px, 0.12, 0.02}, marmVec3{0.018, 0.10, rackD * 0.65})
		marmAddBox(b.leather, marmVec3{px, 0.98, 0.0}, marmVec3{0.022, 0.055, 0.10})
	}
	for i := 0; i < opts.slots; i++ {
		t := (float64(i) + 0.5) / float64(opts.slots)
		rx := -innerW*0.5 + t*innerW
		marmAddTacticalRifle(b, marmVec3{rx, 0.08, -0.04}, rng)
	}

	// Optional tactical helmets, plate-carrier vests on upper shelf, and ammo crates on side/base.
	if opts.shields {
		// Tactical helmets on left half of top shelf
		helmCount := 2
		if opts.slots >= 6 {
			helmCount = 3
		}
		for i := 0; i < helmCount; i++ {
			hx := -innerW*0.36 + float64(i)*0.28
			if hx > innerW*0.05 {
				break
			}
			// FAST-style tactical helmet dome + NVG shroud + side rails
			marmAddSphere(b.shield, marmVec3{hx, gearShelfY + 0.12, 0.02}, 0.115, 0.11, 0.13, 8, 12)
			marmAddBox(b.steel, marmVec3{hx, gearShelfY + 0.15, 0.14}, marmVec3{0.045, 0.05, 0.025})
			marmAddBox(b.brass, marmVec3{hx, gearShelfY + 0.11, 0.02}, marmVec3{0.24, 0.02, 0.06})
		}

		// Plate-carrier armored vest standing on right side of upper shelf
		vx := innerW * 0.28
		marmAddBox(b.shield, marmVec3{vx, gearShelfY + 0.22, 0.04}, marmVec3{0.28, 0.34, 0.11})
		// Three MOLLE magazine pouches across front of vest
		for j := -1; j <= 1; j++ {
			marmAddBox(b.leather, marmVec3{vx + float64(j)*0.08, gearShelfY + 0.15, 0.11}, marmVec3{0.062, 0.13, 0.04})
		}

		// Stacked military ammo crates beside the locker right flank
		cx := rackW*0.5 + 0.22
		marmAddBox(b.shield, marmVec3{cx, 0.13, 0.02}, marmVec3{0.34, 0.26, 0.22})
		marmAddBox(b.brass, marmVec3{cx, 0.23, 0.135}, marmVec3{0.08, 0.035, 0.02})
		marmAddBox(b.shield, marmVec3{cx - 0.02, 0.37, 0.0}, marmVec3{0.30, 0.22, 0.20})
		marmAddBox(b.brass, marmVec3{cx - 0.02, 0.45, 0.105}, marmVec3{0.07, 0.03, 0.02})
	}
}

// ============================================================================
// Preset 4: Samurai Dojo Lacquered Weapon Stand
// ============================================================================

func marmAddKatana(b marmBuckets, center marmVec3, bladeLen float64, flipX float64) {
	// Horizontal katana resting in dojo cradle: gently curved saya/blade, brass tsuba, wrapped tsuka.
	handleLen := bladeLen * 0.28
	startX := -bladeLen * 0.5
	tsubaX := startX + handleLen

	// Wrapped tsuka handle + brass kashira pommel cap
	pPommel := center.add(marmVec3{startX * flipX, 0.015, 0})
	pTsuba := center.add(marmVec3{tsubaX * flipX, 0.004, 0})
	marmAddCylinder(b.leather, pPommel, pTsuba, 0.016, 0.017, 8, true, true)
	marmAddCylinder(b.brass, pPommel, pPommel.add(marmVec3{0.025 * flipX, -0.002, 0}), 0.019, 0.019, 8, true, true)
	// Round brass tsuba handguard
	marmAddCylinder(b.brass,
		pTsuba.add(marmVec3{-0.006 * flipX, 0, 0}),
		pTsuba.add(marmVec3{0.006 * flipX, 0, 0}),
		0.044, 0.044, 14, true, true)

	// Gently curved steel blade in 4 segments toward tip
	segs := 4
	bladeSpan := bladeLen - handleLen
	prev := pTsuba
	for s := 1; s <= segs; s++ {
		f := float64(s) / float64(segs)
		curX := (tsubaX + bladeSpan*f) * flipX
		curveY := 0.004 + 0.042*f*f
		cur := center.add(marmVec3{curX, curveY, 0})
		dir := cur.sub(prev).norm()
		segLen := cur.sub(prev).len()
		up := marmVec3{0, 1, 0}
		if s == segs {
			marmAddBlade(b.steel, prev, dir, up, marmVec3{0, 0, 1}, segLen, 0.032, 0.014, 0.009)
		} else {
			marmAddOrientedBox(b.steel, prev.add(cur).scale(0.5), dir, up, marmVec3{0, 0, 1}, marmVec3{segLen * 1.02, 0.030, 0.009})
		}
		prev = cur
	}
}

func marmBuildSamurai(opts marmOptions, rng *marmRNG, b marmBuckets) {
	standW := 1.15 + 0.14*float64(opts.slots-3)
	halfW := standW * 0.5
	standH := 1.46

	// Curved/stepped lacquered dojo feet with brass end caps.
	for _, side := range []float64{-1, 1} {
		x := side * (halfW - 0.16)
		marmAddBox(b.frame, marmVec3{x, 0.04, 0}, marmVec3{0.09, 0.08, 0.46})
		marmAddBox(b.brass, marmVec3{x, 0.045, 0.23}, marmVec3{0.096, 0.085, 0.03})
		marmAddBox(b.brass, marmVec3{x, 0.045, -0.23}, marmVec3{0.096, 0.085, 0.03})
		// Twin vertical uprights
		marmAddBox(b.frame, marmVec3{x, standH * 0.5, 0}, marmVec3{0.075, standH, 0.075})
		marmAddBox(b.brass, marmVec3{x, standH - 0.06, 0}, marmVec3{0.084, 0.04, 0.084})
	}

	// Lower stretcher rail, katana cradle brackets, and decorative torii-style header beam.
	marmAddBox(b.frame, marmVec3{0, 0.16, 0}, marmVec3{standW - 0.24, 0.065, 0.065})
	marmAddBox(b.frame, marmVec3{0, standH - 0.10, 0}, marmVec3{standW + 0.14, 0.075, 0.09})
	marmAddBox(b.frame, marmVec3{0, standH - 0.02, 0}, marmVec3{standW + 0.26, 0.055, 0.11})
	// Central brass clan mon medallion on top header
	marmAddCylinder(b.brass, marmVec3{0, standH - 0.10, 0.04}, marmVec3{0, standH - 0.10, 0.062}, 0.058, 0.058, 16, true, true)

	// Tiered horizontal katana & wakizashi blades (3 tiers in central bay).
	tiers := 3
	if opts.slots >= 6 {
		tiers = 4
	}
	for i := 0; i < tiers; i++ {
		ty := 0.40 + float64(i)*0.24
		// Cradle hooks on each upright
		for _, side := range []float64{-1, 1} {
			cx := side * (halfW - 0.22)
			marmAddBox(b.frame, marmVec3{cx, ty - 0.02, 0.06}, marmVec3{0.04, 0.03, 0.11})
			marmAddBox(b.frame, marmVec3{cx, ty + 0.01, 0.11}, marmVec3{0.04, 0.05, 0.025})
		}
		bladeLen := 0.94 - float64(i%2)*0.16 + rng.signed(0.03)
		flip := 1.0
		if i%2 == 1 {
			flip = -1.0
		}
		marmAddKatana(b, marmVec3{0, ty + 0.02, 0.08}, bladeLen, flip)
	}

	// Flanking upright yari spears on the outer wing slots.
	spearCount := opts.slots - 1
	if spearCount < 2 {
		spearCount = 2
	}
	for i := 0; i < spearCount; i++ {
		side := -1.0
		idx := i / 2
		if i%2 == 1 {
			side = 1.0
		}
		sx := side * (halfW - 0.04 + float64(idx)*0.09)
		base := marmVec3{sx, 0.04, -0.06}
		dir := marmVec3{side * 0.02, 1.0, 0.02}.norm()
		shaftTop := base.add(dir.scale(1.62 + rng.signed(0.06)))
		marmAddCylinder(b.frame, base, shaftTop, 0.015, 0.016, 8, true, true)
		marmAddCylinder(b.brass, shaftTop.add(dir.scale(-0.06)), shaftTop.add(dir.scale(0.02)), 0.020, 0.020, 8, true, true)
		marmAddBlade(b.steel, shaftTop, dir, marmVec3{1, 0, 0}, marmVec3{0, 0, 1}, 0.34, 0.038, 0.010, 0.014)
	}

	// Optional kabuto samurai helmet & crimson do-armor panel on top/base display stand.
	if opts.shields {
		// Kabuto perched atop central display pedestal on top header
		kY := standH + 0.16
		marmAddCylinder(b.frame, marmVec3{0, standH, 0}, marmVec3{0, kY - 0.06, 0}, 0.04, 0.035, 10, true, true)
		// Steel kabuto bowl
		marmAddSphere(b.steel, marmVec3{0, kY, 0}, 0.145, 0.125, 0.155, 8, 16)
		// Flared crimson shikoro neck-guard plates
		marmAddCylinder(b.shield, marmVec3{0, kY - 0.11, -0.02}, marmVec3{0, kY - 0.03, -0.01}, 0.21, 0.15, 14, false, false)
		// Iconic crescent brass kuwagata horns
		for _, side := range []float64{-1, 1} {
			hornDir := marmVec3{side * 0.65, 0.76, 0.10}.norm()
			marmAddBlade(b.brass, marmVec3{0, kY + 0.03, 0.13}, hornDir, marmVec3{0, 0, 1}, marmVec3{-side * 0.76, 0.65, 0}.norm(), 0.26, 0.044, 0.010, 0.008)
		}
		marmAddSphere(b.brass, marmVec3{0, kY + 0.03, 0.145}, 0.028, 0.028, 0.020, 6, 8)
	}
}

// ============================================================================
// Preset 5: Wall-Mounted Heraldic Oak Plaque & Crossed-Sword Rack
// ============================================================================

func marmBuildWall(opts marmOptions, rng *marmRNG, b marmBuckets) {
	plaqueW := 1.05 + 0.12*float64(opts.slots-3)
	plaqueH := 1.18
	plaqueY := 0.64

	// Grounded floor-cleat display plinth + tall bevel-framed heraldic oak wall plaque.
	marmAddBox(b.frame, marmVec3{0, 0.04, 0}, marmVec3{plaqueW * 0.86, 0.08, 0.22})
	marmAddBox(b.frame, marmVec3{0, plaqueY, -0.02}, marmVec3{plaqueW, plaqueH, 0.06})
	// Raised perimeter moulding trim
	marmAddBox(b.frame, marmVec3{0, plaqueY + plaqueH*0.5 - 0.03, 0.02}, marmVec3{plaqueW + 0.04, 0.06, 0.05})
	marmAddBox(b.frame, marmVec3{0, plaqueY - plaqueH*0.5 + 0.03, 0.02}, marmVec3{plaqueW + 0.04, 0.06, 0.05})
	for _, side := range []float64{-1, 1} {
		marmAddBox(b.frame, marmVec3{side * (plaqueW*0.5 - 0.03), plaqueY, 0.02}, marmVec3{0.06, plaqueH, 0.05})
		// Brass corner bosses
		for _, sy := range []float64{-1, 1} {
			marmAddSphere(b.brass, marmVec3{side * (plaqueW*0.5 - 0.04), plaqueY + sy*(plaqueH*0.5-0.04), 0.048}, 0.024, 0.024, 0.018, 5, 8)
		}
	}

	// Twin crossed longswords mounted diagonally across the heraldic plaque.
	for _, side := range []float64{-1, 1} {
		dir := marmVec3{side * 0.62, 0.78, 0}.norm()
		wVec := marmVec3{-0.78 * side, 0.62, 0}.norm()
		pommel := marmVec3{-side * 0.44, plaqueY - 0.46, 0.055}
		marmAddLongsword(b, pommel, dir, wVec, 1.24)
	}

	// Lower horizontal weapon-peg bar holding `slots` daggers/shortswords.
	pegBarY := 0.22
	marmAddBox(b.frame, marmVec3{0, pegBarY, 0.04}, marmVec3{plaqueW - 0.14, 0.05, 0.07})
	span := plaqueW - 0.30
	for i := 0; i < opts.slots; i++ {
		t := (float64(i) + 0.5) / float64(opts.slots)
		dx := -span*0.5 + t*span
		// Brass mounting peg
		marmAddCylinder(b.brass, marmVec3{dx, pegBarY, 0.05}, marmVec3{dx, pegBarY, 0.11}, 0.010, 0.010, 6, true, true)
		// Upright shortsword / dagger hung from peg
		lenD := 0.46 + rng.signed(0.04)
		marmAddLongsword(b, marmVec3{dx, pegBarY + 0.02, 0.095}, marmVec3{0, 1, 0}, marmVec3{1, 0, 0}, lenD)
	}

	// Optional prominent central coat-of-arms heater shield + top helm crest.
	if opts.shields {
		marmAddHeaterShield(b, marmVec3{0, plaqueY + 0.04, 0.105}, marmVec3{1, 0, 0}, marmVec3{0, 1, 0}, marmVec3{0, 0, 1}, 0.50, 0.64, 0.028)
		marmAddGreatHelm(b, marmVec3{0, plaqueY + plaqueH*0.5 + 0.12, 0.04}, 0.78)
	}
}

// ============================================================================
// Preset 6: Sci-Fi Illuminated Titanium Armory Bay
// ============================================================================

func marmAddEnergyRifle(b marmBuckets, basePos marmVec3, rng *marmRNG) {
	x, y, z := basePos.x, basePos.y, basePos.z
	// Polymer buttstock + ergonomic grip
	marmAddBox(b.leather, marmVec3{x, y + 0.11, z}, marmVec3{0.046, 0.22, 0.11})
	marmAddOrientedBox(b.leather, marmVec3{x, y + 0.34, z - 0.055},
		marmVec3{1, 0, 0}, marmVec3{0, 0.86, -0.51}.norm(), marmVec3{0, 0.51, 0.86}.norm(),
		marmVec3{0.036, 0.12, 0.044})
	// Angular titanium receiver chassis
	marmAddBox(b.steel, marmVec3{x, y + 0.54, z + 0.01}, marmVec3{0.058, 0.42, 0.105})
	// Glowing plasma/energy power core embedded along the receiver
	marmAddCylinder(b.glow, marmVec3{x, y + 0.44, z + 0.048}, marmVec3{x, y + 0.70, z + 0.048}, 0.016, 0.016, 10, true, true)
	marmAddBox(b.glow, marmVec3{x, y + 0.58, z + 0.01}, marmVec3{0.064, 0.22, 0.024})
	// Dual railgun emitter prongs at muzzle
	topY := y + 1.06 + rng.signed(0.03)
	marmAddBox(b.steel, marmVec3{x, (y + 0.74 + topY) * 0.5, z + 0.038}, marmVec3{0.036, topY - (y + 0.74), 0.022})
	marmAddBox(b.steel, marmVec3{x, (y + 0.74 + topY) * 0.5, z - 0.016}, marmVec3{0.036, topY - (y + 0.74), 0.022})
	marmAddBox(b.glow, marmVec3{x, (y + 0.76 + topY) * 0.5, z + 0.011}, marmVec3{0.018, topY - (y + 0.78), 0.022})
	// Brass/gold thermal heat-sink collars
	marmAddBox(b.brass, marmVec3{x, y + 0.76, z + 0.01}, marmVec3{0.062, 0.032, 0.095})
}

func marmBuildSciFi(opts marmOptions, rng *marmRNG, b marmBuckets) {
	bayW := 0.28*float64(opts.slots) + 0.54
	bayH := 2.08
	bayD := 0.62

	// Heavy chamfered deck platform + bulkhead backwall + overhead illuminated canopy.
	marmAddBox(b.frame, marmVec3{0, 0.045, 0.02}, marmVec3{bayW, 0.09, bayD})
	marmAddBox(b.frame, marmVec3{0, bayH * 0.5, -bayD*0.5 + 0.04}, marmVec3{bayW, bayH, 0.08})
	marmAddBox(b.frame, marmVec3{0, bayH - 0.06, 0.04}, marmVec3{bayW + 0.04, 0.12, bayD + 0.06})

	// Twin sloped side bulkhead ribs with vertical glowing LED bay strips.
	for _, side := range []float64{-1, 1} {
		sx := side * (bayW*0.5 - 0.04)
		marmAddBox(b.frame, marmVec3{sx, bayH * 0.5, -0.02}, marmVec3{0.08, bayH, bayD * 0.88})
		marmAddBox(b.glow, marmVec3{sx - side*0.042, bayH * 0.52, bayD * 0.36}, marmVec3{0.016, bayH * 0.78, 0.024})
		marmAddBox(b.brass, marmVec3{sx, 0.14, bayD * 0.36}, marmVec3{0.09, 0.06, 0.08})
	}

	// Overhead LED light bar + magnetic clamp rail.
	marmAddBox(b.glow, marmVec3{0, bayH - 0.125, bayD * 0.22}, marmVec3{bayW - 0.22, 0.022, 0.07})
	marmAddBox(b.steel, marmVec3{0, 0.96, -0.14}, marmVec3{bayW - 0.18, 0.07, 0.10})
	// Upper storage shelf
	shelfY := 1.48
	marmAddBox(b.frame, marmVec3{0, shelfY, -0.04}, marmVec3{bayW - 0.16, 0.045, bayD * 0.72})

	// Stock `slots` glowing energy rifles in magnetic clamp cradles.
	innerW := bayW - 0.26
	for i := 0; i < opts.slots; i++ {
		t := (float64(i) + 0.5) / float64(opts.slots)
		rx := -innerW*0.5 + t*innerW
		// Magnetic floor socket + back clamp
		marmAddCylinder(b.brass, marmVec3{rx, 0.09, -0.04}, marmVec3{rx, 0.12, -0.04}, 0.075, 0.065, 10, true, true)
		marmAddBox(b.steel, marmVec3{rx, 0.96, -0.08}, marmVec3{0.085, 0.06, 0.09})
		marmAddEnergyRifle(b, marmVec3{rx, 0.12, -0.04}, rng)
	}

	// Optional modular pressurized armor canisters & futuristic visor helmet on upper shelf.
	if opts.shields {
		canCount := 2
		if opts.slots >= 6 {
			canCount = 3
		}
		for i := 0; i < canCount; i++ {
			t := (float64(i) + 0.5) / float64(canCount)
			cx := -innerW*0.38 + t*(innerW*0.76)
			// Pressurized armor canister with glowing charge ring
			marmAddCylinder(b.shield, marmVec3{cx, shelfY + 0.03, -0.04}, marmVec3{cx, shelfY + 0.34, -0.04}, 0.085, 0.085, 14, true, true)
			marmAddTorus(b.glow, marmVec3{cx, shelfY + 0.26, -0.04}, marmVec3{0, 1, 0}, 0.088, 0.011, 14, 6)
			marmAddCylinder(b.brass, marmVec3{cx, shelfY + 0.34, -0.04}, marmVec3{cx, shelfY + 0.38, -0.04}, 0.055, 0.045, 12, true, true)
		}
		// Sleek sci-fi visor helmet beside right bay flank on deck plinth
		hx := bayW*0.5 + 0.18
		marmAddBox(b.frame, marmVec3{hx, 0.04, 0}, marmVec3{0.28, 0.08, 0.28})
		marmAddSphere(b.shield, marmVec3{hx, 0.22, 0}, 0.125, 0.135, 0.14, 8, 14)
		marmAddBox(b.glow, marmVec3{hx, 0.23, 0.115}, marmVec3{0.16, 0.055, 0.04})
	}
}
