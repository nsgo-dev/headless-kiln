package authormeshtelevision

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mtnkDefaultPreset       = "mbt"
	mtnkDefaultLength       = 6.8
	mtnkDefaultWidth        = 3.6
	mtnkDefaultHeight       = 2.4
	mtnkDefaultBarrelLength = 4.8
	mtnkDefaultTurretYaw    = 0.0
	mtnkDefaultBarrelPitch  = 3.0
	mtnkDefaultWheelCount   = 6
	mtnkDefaultSegments     = 16
	mtnkDefaultTrackColor   = "#26282a"
	mtnkDefaultGunColor     = "#3d4147"
	mtnkDefaultSeed         = int64(1)

	mtnkMinWheelCount  = 3
	mtnkMaxWheelCount  = 10
	mtnkMinSegments    = 8
	mtnkMaxSegments    = 48
	mtnkMinBarrelPitch = -15.0
	mtnkMaxBarrelPitch = 45.0
)

// MeshTankOptions configures BuildMeshTank and WriteMeshTankGLB.
type MeshTankOptions struct {
	Preset       string
	Length       float64
	Width        float64
	Height       float64
	BarrelLength float64
	TurretYaw    float64
	BarrelPitch  float64
	WheelCount   int
	Segments     int
	Seed         int64
	ArmorColor   string
	TrackColor   string
	GunColor     string
	AccentColor  string
}

// DefaultMeshTankOptions returns the default armored vehicle generator options.
func DefaultMeshTankOptions() MeshTankOptions {
	return MeshTankOptions{
		Preset:       mtnkDefaultPreset,
		Length:       mtnkDefaultLength,
		Width:        mtnkDefaultWidth,
		Height:       mtnkDefaultHeight,
		BarrelLength: mtnkDefaultBarrelLength,
		TurretYaw:    mtnkDefaultTurretYaw,
		BarrelPitch:  mtnkDefaultBarrelPitch,
		WheelCount:   mtnkDefaultWheelCount,
		Segments:     mtnkDefaultSegments,
		Seed:         mtnkDefaultSeed,
		TrackColor:   mtnkDefaultTrackColor,
		GunColor:     mtnkDefaultGunColor,
	}
}

// MeshTankReport summarizes a BuildMeshTank or WriteMeshTankGLB run.
type MeshTankReport struct {
	Output       string     `json:"output,omitempty"`
	Preset       string     `json:"preset"`
	Length       float64    `json:"length"`
	Width        float64    `json:"width"`
	Height       float64    `json:"height"`
	BarrelLength float64    `json:"barrelLength"`
	TurretYaw    float64    `json:"turretYaw"`
	BarrelPitch  float64    `json:"barrelPitch"`
	WheelCount   int        `json:"wheelCount"`
	Segments     int        `json:"segments"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mtnkNormalizedOpts struct {
	preset       string
	length       float64
	width        float64
	height       float64
	barrelLength float64
	turretYaw    float64
	barrelPitch  float64
	wheelCount   int
	segments     int
	seed         int64
	armorColor   [3]float64
	trackColor   [3]float64
	gunColor     [3]float64
	accentColor  [3]float64
}

func mtnkDefaultArmorColorHex(preset string) string {
	switch preset {
	case "ww2":
		return "#4e5942"
	case "heavy":
		return "#5a5e63"
	case "hover":
		return "#47515c"
	case "ifv":
		return "#a69878"
	default:
		return "#5b634b"
	}
}

func mtnkDefaultAccentColorHex(preset string) string {
	switch preset {
	case "hover":
		return "#22e5ff"
	default:
		return "#ffaa33"
	}
}

func mtnkNormalizeOptions(opts MeshTankOptions) (mtnkNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mtnkDefaultPreset
	}
	switch preset {
	case "mbt", "ww2", "heavy", "hover", "ifv":
	default:
		return mtnkNormalizedOpts{}, fmt.Errorf("gen mesh tank: unsupported preset %q (want mbt, ww2, heavy, hover, or ifv)", opts.Preset)
	}

	if !mtnkIsFinite(opts.Length) || opts.Length <= 0 {
		return mtnkNormalizedOpts{}, fmt.Errorf("gen mesh tank: length must be finite and > 0, got %v", opts.Length)
	}
	if !mtnkIsFinite(opts.Width) || opts.Width <= 0 {
		return mtnkNormalizedOpts{}, fmt.Errorf("gen mesh tank: width must be finite and > 0, got %v", opts.Width)
	}
	if !mtnkIsFinite(opts.Height) || opts.Height <= 0 {
		return mtnkNormalizedOpts{}, fmt.Errorf("gen mesh tank: height must be finite and > 0, got %v", opts.Height)
	}
	if !mtnkIsFinite(opts.BarrelLength) || opts.BarrelLength <= 0 {
		return mtnkNormalizedOpts{}, fmt.Errorf("gen mesh tank: barrel-length must be finite and > 0, got %v", opts.BarrelLength)
	}
	if !mtnkIsFinite(opts.TurretYaw) {
		return mtnkNormalizedOpts{}, fmt.Errorf("gen mesh tank: turret-yaw must be finite, got %v", opts.TurretYaw)
	}
	if !mtnkIsFinite(opts.BarrelPitch) || opts.BarrelPitch < mtnkMinBarrelPitch || opts.BarrelPitch > mtnkMaxBarrelPitch {
		return mtnkNormalizedOpts{}, fmt.Errorf("gen mesh tank: barrel-pitch must be in [%v, %v], got %v", mtnkMinBarrelPitch, mtnkMaxBarrelPitch, opts.BarrelPitch)
	}
	if opts.WheelCount < mtnkMinWheelCount || opts.WheelCount > mtnkMaxWheelCount {
		return mtnkNormalizedOpts{}, fmt.Errorf("gen mesh tank: wheel-count must be in [%d, %d], got %d", mtnkMinWheelCount, mtnkMaxWheelCount, opts.WheelCount)
	}
	if opts.Segments < mtnkMinSegments || opts.Segments > mtnkMaxSegments {
		return mtnkNormalizedOpts{}, fmt.Errorf("gen mesh tank: segments must be in [%d, %d], got %d", mtnkMinSegments, mtnkMaxSegments, opts.Segments)
	}

	rawArmor := strings.TrimSpace(opts.ArmorColor)
	if rawArmor == "" {
		rawArmor = mtnkDefaultArmorColorHex(preset)
	}
	armorColor, err := mtnkParseHexRGBLinear(rawArmor)
	if err != nil {
		return mtnkNormalizedOpts{}, diag.Usagef("-armor-color: %v", err)
	}

	rawTrack := strings.TrimSpace(opts.TrackColor)
	if rawTrack == "" {
		rawTrack = mtnkDefaultTrackColor
	}
	trackColor, err := mtnkParseHexRGBLinear(rawTrack)
	if err != nil {
		return mtnkNormalizedOpts{}, diag.Usagef("-track-color: %v", err)
	}

	rawGun := strings.TrimSpace(opts.GunColor)
	if rawGun == "" {
		rawGun = mtnkDefaultGunColor
	}
	gunColor, err := mtnkParseHexRGBLinear(rawGun)
	if err != nil {
		return mtnkNormalizedOpts{}, diag.Usagef("-gun-color: %v", err)
	}

	rawAccent := strings.TrimSpace(opts.AccentColor)
	if rawAccent == "" {
		rawAccent = mtnkDefaultAccentColorHex(preset)
	}
	accentColor, err := mtnkParseHexRGBLinear(rawAccent)
	if err != nil {
		return mtnkNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	return mtnkNormalizedOpts{
		preset:       preset,
		length:       opts.Length,
		width:        opts.Width,
		height:       opts.Height,
		barrelLength: opts.BarrelLength,
		turretYaw:    opts.TurretYaw,
		barrelPitch:  opts.BarrelPitch,
		wheelCount:   opts.WheelCount,
		segments:     opts.Segments,
		seed:         opts.Seed,
		armorColor:   armorColor,
		trackColor:   trackColor,
		gunColor:     gunColor,
		accentColor:  accentColor,
	}, nil
}

// BuildMeshTank constructs a deterministic procedural armored vehicle model.
func BuildMeshTank(opts MeshTankOptions) (*scenemodel.Built, MeshTankReport, error) {
	cfg, err := mtnkNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTankReport{}, err
	}

	armor := &mtnkSubmesh{}
	tracks := &mtnkSubmesh{}
	gun := &mtnkSubmesh{}
	emissive := &mtnkSubmesh{}
	rng := mtnkNewRNG(cfg.seed)

	switch cfg.preset {
	case "mbt":
		mtnkBuildMBT(cfg, rng, armor, tracks, gun, emissive)
	case "ww2":
		mtnkBuildWW2(cfg, rng, armor, tracks, gun, emissive)
	case "heavy":
		mtnkBuildHeavy(cfg, rng, armor, tracks, gun, emissive)
	case "hover":
		mtnkBuildHover(cfg, rng, armor, tracks, gun, emissive)
	case "ifv":
		mtnkBuildIFV(cfg, rng, armor, tracks, gun, emissive)
	}

	armorRough := float32(0.68)
	armorMetal := float32(0.22)
	trackRough := float32(0.78)
	trackMetal := float32(0.32)
	gunRough := float32(0.36)
	gunMetal := float32(0.78)
	emissiveGain := float32(1.4)

	switch cfg.preset {
	case "ww2":
		armorRough = 0.72
		armorMetal = 0.26
	case "heavy":
		armorRough = 0.64
		armorMetal = 0.34
	case "hover":
		armorRough = 0.42
		armorMetal = 0.56
		trackRough = 0.48
		trackMetal = 0.65
		emissiveGain = 2.0
	case "ifv":
		armorRough = 0.70
		armorMetal = 0.18
	}

	armorMat := scenemodel.Material{
		Name: "tank_armor",
		BaseColor: math3d.Vec4{
			X: float32(cfg.armorColor[0]),
			Y: float32(cfg.armorColor[1]),
			Z: float32(cfg.armorColor[2]),
			W: 1.0,
		},
		Roughness: armorRough,
		Metallic:  armorMetal,
	}
	trackMat := scenemodel.Material{
		Name: "tank_tracks",
		BaseColor: math3d.Vec4{
			X: float32(cfg.trackColor[0]),
			Y: float32(cfg.trackColor[1]),
			Z: float32(cfg.trackColor[2]),
			W: 1.0,
		},
		Roughness: trackRough,
		Metallic:  trackMetal,
	}
	gunMat := scenemodel.Material{
		Name: "tank_gunmetal",
		BaseColor: math3d.Vec4{
			X: float32(cfg.gunColor[0]),
			Y: float32(cfg.gunColor[1]),
			Z: float32(cfg.gunColor[2]),
			W: 1.0,
		},
		Roughness: gunRough,
		Metallic:  gunMetal,
	}
	emissiveMat := scenemodel.Material{
		Name: "tank_emissive",
		BaseColor: math3d.Vec4{
			X: float32(cfg.accentColor[0]),
			Y: float32(cfg.accentColor[1]),
			Z: float32(cfg.accentColor[2]),
			W: 1.0,
		},
		Roughness: 0.18,
		Metallic:  0.10,
		Emissive: math3d.Vec3{
			X: float32(cfg.accentColor[0]) * emissiveGain,
			Y: float32(cfg.accentColor[1]) * emissiveGain,
			Z: float32(cfg.accentColor[2]) * emissiveGain,
		},
	}

	submeshes := []*mtnkSubmesh{armor, tracks, gun, emissive}
	mats := []scenemodel.Material{armorMat, trackMat, gunMat, emissiveMat}
	parts := make([]scenemodel.Part, 0, len(submeshes))
	for i, sm := range submeshes {
		if len(sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.WithArea(sm.positions, sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[i],
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("tank")
	if err := root.AddChild(node); err != nil {
		return nil, MeshTankReport{}, fmt.Errorf("gen mesh tank: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"tank": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "tank",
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

	rep := MeshTankReport{
		Preset:       cfg.preset,
		Length:       cfg.length,
		Width:        cfg.width,
		Height:       cfg.height,
		BarrelLength: cfg.barrelLength,
		TurretYaw:    cfg.turretYaw,
		BarrelPitch:  cfg.barrelPitch,
		WheelCount:   cfg.wheelCount,
		Segments:     cfg.segments,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		BoundsMin:    mtnkCleanVec3(bMin),
		BoundsMax:    mtnkCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshTankGLB generates a procedural armored vehicle and writes it atomically to outPath.
func WriteMeshTankGLB(outPath string, opts MeshTankOptions) (MeshTankReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTankReport{}, errors.New("gen mesh tank: output path is required")
	}

	built, rep, err := BuildMeshTank(opts)
	if err != nil {
		return MeshTankReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTankReport{}, fmt.Errorf("gen mesh tank: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTankReport{}, fmt.Errorf("gen mesh tank: mkdir: %w", err)
	}
	if err := mtnkWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTankReport{}, fmt.Errorf("gen mesh tank: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mtnkSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mtnkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtnkSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtnkNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtnkSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtnkSubmesh) AddQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type mtnkVec3 struct {
	x, y, z float64
}

func mtnkAdd(a, b mtnkVec3) mtnkVec3 { return mtnkVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mtnkSub(a, b mtnkVec3) mtnkVec3 { return mtnkVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mtnkScale(a mtnkVec3, s float64) mtnkVec3 { return mtnkVec3{a.x * s, a.y * s, a.z * s} }

func mtnkDot(a, b mtnkVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mtnkCross(a, b mtnkVec3) mtnkVec3 {
	return mtnkVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mtnkNorm(v mtnkVec3) mtnkVec3 {
	nx, ny, nz := mtnkNormalize3(v.x, v.y, v.z)
	return mtnkVec3{nx, ny, nz}
}

// mtnkFrame is a right-handed orthonormal local coordinate frame.
type mtnkFrame struct {
	origin mtnkVec3
	right  mtnkVec3
	up     mtnkVec3
	fwd    mtnkVec3
}

func mtnkWorldFrame() mtnkFrame {
	return mtnkFrame{
		origin: mtnkVec3{0, 0, 0},
		right:  mtnkVec3{1, 0, 0},
		up:     mtnkVec3{0, 1, 0},
		fwd:    mtnkVec3{0, 0, 1},
	}
}

func mtnkYawFrame(origin mtnkVec3, yawDeg float64) mtnkFrame {
	rad := yawDeg * math.Pi / 180.0
	s, c := math.Sin(rad), math.Cos(rad)
	return mtnkFrame{
		origin: origin,
		right:  mtnkVec3{c, 0, -s},
		up:     mtnkVec3{0, 1, 0},
		fwd:    mtnkVec3{s, 0, c},
	}
}

func (f mtnkFrame) Point(x, y, z float64) mtnkVec3 {
	return mtnkVec3{
		x: f.origin.x + f.right.x*x + f.up.x*y + f.fwd.x*z,
		y: f.origin.y + f.right.y*x + f.up.y*y + f.fwd.y*z,
		z: f.origin.z + f.right.z*x + f.up.z*y + f.fwd.z*z,
	}
}

func (f mtnkFrame) Dir(x, y, z float64) mtnkVec3 {
	return mtnkNorm(mtnkVec3{
		x: f.right.x*x + f.up.x*y + f.fwd.x*z,
		y: f.right.y*x + f.up.y*y + f.fwd.y*z,
		z: f.right.z*x + f.up.z*y + f.fwd.z*z,
	})
}

// pitchChild returns a child frame pitched upward by pitchDeg around local +X (right).
func (f mtnkFrame) pitchChild(localOrigin mtnkVec3, pitchDeg float64) mtnkFrame {
	rad := pitchDeg * math.Pi / 180.0
	s, c := math.Sin(rad), math.Cos(rad)
	// Pitching nose (+fwd) upward toward +up:
	// newFwd = fwd*cos + up*sin
	// newUp  = up*cos - fwd*sin
	newFwd := mtnkNorm(mtnkAdd(mtnkScale(f.fwd, c), mtnkScale(f.up, s)))
	newUp := mtnkNorm(mtnkSub(mtnkScale(f.up, c), mtnkScale(f.fwd, s)))
	return mtnkFrame{
		origin: f.Point(localOrigin.x, localOrigin.y, localOrigin.z),
		right:  f.right,
		up:     newUp,
		fwd:    newFwd,
	}
}

// mtnkAddFlatQuad adds a planar quad (p0, p1, p2, p3 in CCW order viewed from outside) in frame space.
func mtnkAddFlatQuad(m *mtnkSubmesh, f mtnkFrame, p0, p1, p2, p3 mtnkVec3) {
	w0 := f.Point(p0.x, p0.y, p0.z)
	w1 := f.Point(p1.x, p1.y, p1.z)
	w2 := f.Point(p2.x, p2.y, p2.z)
	w3 := f.Point(p3.x, p3.y, p3.z)
	n := mtnkNorm(mtnkCross(mtnkSub(w1, w0), mtnkSub(w2, w0)))
	i0 := m.AddVertex(w0.x, w0.y, w0.z, n.x, n.y, n.z, 0, 0)
	i1 := m.AddVertex(w1.x, w1.y, w1.z, n.x, n.y, n.z, 1, 0)
	i2 := m.AddVertex(w2.x, w2.y, w2.z, n.x, n.y, n.z, 1, 1)
	i3 := m.AddVertex(w3.x, w3.y, w3.z, n.x, n.y, n.z, 0, 1)
	m.AddQuad(i0, i1, i2, i3)
}

// mtnkAddBox adds a solid axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz) in frame space.
func mtnkAddBox(m *mtnkSubmesh, f mtnkFrame, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	mtnkAddFlatQuad(m, f, mtnkVec3{x0, y0, z1}, mtnkVec3{x1, y0, z1}, mtnkVec3{x1, y1, z1}, mtnkVec3{x0, y1, z1})
	// -Z back
	mtnkAddFlatQuad(m, f, mtnkVec3{x1, y0, z0}, mtnkVec3{x0, y0, z0}, mtnkVec3{x0, y1, z0}, mtnkVec3{x1, y1, z0})
	// +X right
	mtnkAddFlatQuad(m, f, mtnkVec3{x1, y0, z1}, mtnkVec3{x1, y0, z0}, mtnkVec3{x1, y1, z0}, mtnkVec3{x1, y1, z1})
	// -X left
	mtnkAddFlatQuad(m, f, mtnkVec3{x0, y0, z0}, mtnkVec3{x0, y0, z1}, mtnkVec3{x0, y1, z1}, mtnkVec3{x0, y1, z0})
	// +Y top
	mtnkAddFlatQuad(m, f, mtnkVec3{x0, y1, z1}, mtnkVec3{x1, y1, z1}, mtnkVec3{x1, y1, z0}, mtnkVec3{x0, y1, z0})
	// -Y bottom
	mtnkAddFlatQuad(m, f, mtnkVec3{x0, y0, z0}, mtnkVec3{x1, y0, z0}, mtnkVec3{x1, y0, z1}, mtnkVec3{x0, y0, z1})
}

// mtnkAddExtrudedYZ extrudes a convex polygon in the (y, z) plane along X from x0 to x1 (x0 < x1).
// ptsYZ must be ordered counter-clockwise when viewed from +X (i.e. right-hand rule pointing +X: cross(dY, dZ) -> +X,
// specifically in (y, z) coords, signed area sum(y_i*z_{i+1} - y_{i+1}*z_i) > 0 gives +X normal? Let's verify via centroid).
func mtnkAddExtrudedYZ(m *mtnkSubmesh, f mtnkFrame, x0, x1 float64, ptsYZ [][2]float64) {
	nPts := len(ptsYZ)
	if nPts < 3 || x1 <= x0 {
		return
	}
	// Ensure consistent orientation: compute centroid and signed area in (z, y) plane.
	// In right-handed (x, y, z): for a face at x = x1 with outward normal +X,
	// (0, y1-y0, z1-z0) x (0, y2-y0, z2-z0) = ((y1-y0)(z2-z0) - (z1-z0)(y2-y0), 0, 0).
	// So signed area sum(y_i*z_{i+1} - z_i*y_{i+1}) > 0 means CCW viewed from +X!
	area := 0.0
	cy, cz := 0.0, 0.0
	for i := 0; i < nPts; i++ {
		j := (i + 1) % nPts
		area += ptsYZ[i][0]*ptsYZ[j][1] - ptsYZ[i][1]*ptsYZ[j][0]
		cy += ptsYZ[i][0]
		cz += ptsYZ[i][1]
	}
	cy /= float64(nPts)
	cz /= float64(nPts)

	pts := make([][2]float64, nPts)
	copy(pts, ptsYZ)
	if area < 0 {
		for i, j := 0, nPts-1; i < j; i, j = i+1, j-1 {
			pts[i], pts[j] = pts[j], pts[i]
		}
	}

	// +X cap (normal +X)
	nxPos := f.Dir(1, 0, 0)
	cPos := f.Point(x1, cy, cz)
	cPosIdx := m.AddVertex(cPos.x, cPos.y, cPos.z, nxPos.x, nxPos.y, nxPos.z, 0.5, 0.5)
	posRing := make([]uint32, nPts)
	for i, p := range pts {
		w := f.Point(x1, p[0], p[1])
		posRing[i] = m.AddVertex(w.x, w.y, w.z, nxPos.x, nxPos.y, nxPos.z, float64(i)/float64(nPts), 1)
	}
	for i := 0; i < nPts; i++ {
		j := (i + 1) % nPts
		m.AddTri(cPosIdx, posRing[i], posRing[j])
	}

	// -X cap (normal -X, reversed winding)
	nxNeg := f.Dir(-1, 0, 0)
	cNeg := f.Point(x0, cy, cz)
	cNegIdx := m.AddVertex(cNeg.x, cNeg.y, cNeg.z, nxNeg.x, nxNeg.y, nxNeg.z, 0.5, 0.5)
	negRing := make([]uint32, nPts)
	for i, p := range pts {
		w := f.Point(x0, p[0], p[1])
		negRing[i] = m.AddVertex(w.x, w.y, w.z, nxNeg.x, nxNeg.y, nxNeg.z, float64(i)/float64(nPts), 0)
	}
	for i := 0; i < nPts; i++ {
		j := (i + 1) % nPts
		m.AddTri(cNegIdx, negRing[j], negRing[i])
	}

	// Side quads connecting edge i -> j from x0 to x1.
	for i := 0; i < nPts; i++ {
		j := (i + 1) % nPts
		p0 := mtnkVec3{x0, pts[i][0], pts[i][1]}
		p1 := mtnkVec3{x1, pts[i][0], pts[i][1]}
		p2 := mtnkVec3{x1, pts[j][0], pts[j][1]}
		p3 := mtnkVec3{x0, pts[j][0], pts[j][1]}
		// Check outward normal vs direction from centroid.
		mid := mtnkVec3{(x0 + x1) * 0.5, (pts[i][0] + pts[j][0]) * 0.5, (pts[i][1] + pts[j][1]) * 0.5}
		out := mtnkVec3{0, mid.y - cy, mid.z - cz}
		n := mtnkCross(mtnkSub(p1, p0), mtnkSub(p2, p0))
		if mtnkDot(n, out) < 0 {
			mtnkAddFlatQuad(m, f, p0, p3, p2, p1)
		} else {
			mtnkAddFlatQuad(m, f, p0, p1, p2, p3)
		}
	}
}

// mtnkAddLoftedXZ lofts a convex polygon in (x, z) from y0 (bottom) to y1 (top) with outward normals.
func mtnkAddLoftedXZ(m *mtnkSubmesh, f mtnkFrame, y0, y1 float64, botXZ, topXZ [][2]float64) {
	nPts := len(botXZ)
	if nPts < 3 || len(topXZ) != nPts || y1 <= y0 {
		return
	}
	// Ensure CCW viewed from +Y: in (x, z), cross((x1-x0,0,z1-z0), (x2-x0,0,z2-z0)) has Y = (z1-z0)(x2-x0) - (x1-x0)(z2-z0).
	// So sum(z_i*x_{i+1} - x_i*z_{i+1}) > 0 means CCW viewed from +Y.
	area := 0.0
	bcx, bcz := 0.0, 0.0
	tcx, tcz := 0.0, 0.0
	for i := 0; i < nPts; i++ {
		j := (i + 1) % nPts
		area += botXZ[i][1]*botXZ[j][0] - botXZ[i][0]*botXZ[j][1]
		bcx += botXZ[i][0]
		bcz += botXZ[i][1]
		tcx += topXZ[i][0]
		tcz += topXZ[i][1]
	}
	bcx /= float64(nPts)
	bcz /= float64(nPts)
	tcx /= float64(nPts)
	tcz /= float64(nPts)

	bot := make([][2]float64, nPts)
	top := make([][2]float64, nPts)
	copy(bot, botXZ)
	copy(top, topXZ)
	if area < 0 {
		for i, j := 0, nPts-1; i < j; i, j = i+1, j-1 {
			bot[i], bot[j] = bot[j], bot[i]
			top[i], top[j] = top[j], top[i]
		}
	}

	// Top cap (+Y)
	nTop := f.Dir(0, 1, 0)
	ct := f.Point(tcx, y1, tcz)
	ctIdx := m.AddVertex(ct.x, ct.y, ct.z, nTop.x, nTop.y, nTop.z, 0.5, 0.5)
	topRing := make([]uint32, nPts)
	for i, p := range top {
		w := f.Point(p[0], y1, p[1])
		topRing[i] = m.AddVertex(w.x, w.y, w.z, nTop.x, nTop.y, nTop.z, float64(i)/float64(nPts), 1)
	}
	for i := 0; i < nPts; i++ {
		j := (i + 1) % nPts
		m.AddTri(ctIdx, topRing[i], topRing[j])
	}

	// Bottom cap (-Y)
	nBot := f.Dir(0, -1, 0)
	cb := f.Point(bcx, y0, bcz)
	cbIdx := m.AddVertex(cb.x, cb.y, cb.z, nBot.x, nBot.y, nBot.z, 0.5, 0.5)
	botRing := make([]uint32, nPts)
	for i, p := range bot {
		w := f.Point(p[0], y0, p[1])
		botRing[i] = m.AddVertex(w.x, w.y, w.z, nBot.x, nBot.y, nBot.z, float64(i)/float64(nPts), 0)
	}
	for i := 0; i < nPts; i++ {
		j := (i + 1) % nPts
		m.AddTri(cbIdx, botRing[j], botRing[i])
	}

	// Side faces
	center := mtnkVec3{(bcx + tcx) * 0.5, (y0 + y1) * 0.5, (bcz + tcz) * 0.5}
	for i := 0; i < nPts; i++ {
		j := (i + 1) % nPts
		p0 := mtnkVec3{bot[i][0], y0, bot[i][1]}
		p1 := mtnkVec3{bot[j][0], y0, bot[j][1]}
		p2 := mtnkVec3{top[j][0], y1, top[j][1]}
		p3 := mtnkVec3{top[i][0], y1, top[i][1]}
		mid := mtnkScale(mtnkAdd(mtnkAdd(p0, p1), mtnkAdd(p2, p3)), 0.25)
		out := mtnkSub(mid, center)
		n := mtnkCross(mtnkSub(p1, p0), mtnkSub(p2, p0))
		if mtnkDot(n, out) < 0 {
			mtnkAddFlatQuad(m, f, p0, p3, p2, p1)
		} else {
			mtnkAddFlatQuad(m, f, p0, p1, p2, p3)
		}
	}
}

// mtnkAddCylinder adds a smooth-sided tapered cylinder from p0 (radius r0) to p1 (radius r1) in frame space.
func mtnkAddCylinder(m *mtnkSubmesh, f mtnkFrame, p0, p1 mtnkVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	w0 := f.Point(p0.x, p0.y, p0.z)
	w1 := f.Point(p1.x, p1.y, p1.z)
	axis := mtnkSub(w1, w0)
	length := math.Sqrt(mtnkDot(axis, axis))
	if length <= 1e-9 {
		return
	}
	dir := mtnkScale(axis, 1.0/length)

	ref := mtnkVec3{0, 1, 0}
	if math.Abs(mtnkDot(dir, ref)) > 0.92 {
		ref = mtnkVec3{1, 0, 0}
	}
	u := mtnkNorm(mtnkCross(ref, dir))
	v := mtnkNorm(mtnkCross(dir, u))

	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mtnkAdd(mtnkScale(u, ca), mtnkScale(v, sa))
		n := mtnkNorm(mtnkAdd(radDir, mtnkScale(dir, slope)))

		v0 := mtnkAdd(w0, mtnkScale(radDir, r0))
		v1 := mtnkAdd(w1, mtnkScale(radDir, r1))
		ring0[i] = m.AddVertex(v0.x, v0.y, v0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = m.AddVertex(v1.x, v1.y, v1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		// Check winding: (ring0[i] -> ring0[i+1] -> ring1[i+1])
		// As ang increases from u toward v, u x v = dir, so tangent is +v at ang=0.
		// (v0_next - v0) x (v1 - v0) = (+v) x (+dir) = +u (outward)!
		m.AddQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-9 {
		nCap := mtnkScale(dir, -1)
		cIdx := m.AddVertex(w0.x, w0.y, w0.z, nCap.x, nCap.y, nCap.z, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mtnkAdd(mtnkScale(u, ca), mtnkScale(v, sa))
			vp := mtnkAdd(w0, mtnkScale(radDir, r0))
			capRing[i] = m.AddVertex(vp.x, vp.y, vp.z, nCap.x, nCap.y, nCap.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.AddTri(cIdx, capRing[j], capRing[i])
		}
	}

	if cap1 && r1 > 1e-9 {
		nCap := dir
		cIdx := m.AddVertex(w1.x, w1.y, w1.z, nCap.x, nCap.y, nCap.z, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mtnkAdd(mtnkScale(u, ca), mtnkScale(v, sa))
			vp := mtnkAdd(w1, mtnkScale(radDir, r1))
			capRing[i] = m.AddVertex(vp.x, vp.y, vp.z, nCap.x, nCap.y, nCap.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.AddTri(cIdx, capRing[i], capRing[j])
		}
	}
}

// mtnkAddDome adds an ellipsoidal dome (upper half from equator y=0 to pole y=ry) in frame space, optionally capped at bottom.
func mtnkAddDome(m *mtnkSubmesh, f mtnkFrame, center mtnkVec3, rx, ry, rz float64, segs, rings int, capBottom bool) {
	if segs < 6 {
		segs = 6
	}
	if rings < 3 {
		rings = 3
	}

	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * (math.Pi * 0.5) // 0 at equator, pi/2 at pole
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			lx := center.x + rx*cp*ct
			ly := center.y + ry*sp
			lz := center.z + rz*cp*st
			// Ellipsoid outward normal
			nx := (cp * ct) / math.Max(rx, 1e-6)
			ny := sp / math.Max(ry, 1e-6)
			nz := (cp * st) / math.Max(rz, 1e-6)
			if r == rings {
				nx, ny, nz = 0, 1, 0
			}
			wp := f.Point(lx, ly, lz)
			wn := f.Dir(nx, ny, nz)
			grid[r][s] = m.AddVertex(wp.x, wp.y, wp.z, wn.x, wn.y, wn.z, u, v)
		}
	}

	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			// Verify winding: at theta=0 (+X), increasing theta moves toward +Z, increasing phi moves toward +Y.
			// (+Z) x (+Y) = -X (inward), so we wind (r, s) -> (r+1, s) -> (r+1, s+1) -> (r, s+1) which gives (+Y) x (+Z) = +X (outward)!
			m.AddQuad(grid[r][s], grid[r+1][s], grid[r+1][s+1], grid[r][s+1])
		}
	}

	if capBottom {
		nBot := f.Dir(0, -1, 0)
		wc := f.Point(center.x, center.y, center.z)
		cIdx := m.AddVertex(wc.x, wc.y, wc.z, nBot.x, nBot.y, nBot.z, 0.5, 0.5)
		ring := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			theta := float64(s) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			wp := f.Point(center.x+rx*ct, center.y, center.z+rz*st)
			ring[s] = m.AddVertex(wp.x, wp.y, wp.z, nBot.x, nBot.y, nBot.z, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			m.AddTri(cIdx, ring[s], ring[sn])
		}
	}
}

// mtnkAddTrackAssembly builds one continuous caterpillar track loop with road wheels, drive sprocket, idler, and return rollers.
// Grounded cleanly at y = 0.
func mtnkAddTrackAssembly(tracks, gun *mtnkSubmesh, f mtnkFrame, xCenter, trackW, trackH, zRear, zFront float64, wheelCount, segs int) {
	x0 := xCenter - trackW*0.5
	x1 := xCenter + trackW*0.5
	beltT := math.Max(0.045, trackH*0.09)
	sprocketR := trackH * 0.36
	roadR := trackH * 0.34

	zBotRear := zRear + trackH*0.42
	zBotFront := zFront - trackH*0.42
	ySprocket := trackH - sprocketR

	// Outer continuous track silhouette (grounded at y = 0).
	outerProfile := [][2]float64{
		{0.0, zBotRear},
		{0.0, zBotFront},
		{ySprocket - sprocketR*0.25, zFront},
		{trackH, zFront - trackH*0.22},
		{trackH, zRear + trackH*0.22},
		{ySprocket - sprocketR*0.25, zRear},
	}
	// Outer tread shell (upper, lower, front/rear angled runs as thick band segments so road wheels are visible on the sides).
	// Bottom tread run (y = 0 .. beltT)
	mtnkAddBox(tracks, f, xCenter, beltT*0.5, (zBotRear+zBotFront)*0.5, trackW, beltT, zBotFront-zBotRear)
	// Top tread run (y = trackH - beltT .. trackH)
	mtnkAddBox(tracks, f, xCenter, trackH-beltT*0.5, (zRear+zFront)*0.5, trackW, beltT, (zFront-zRear)-trackH*0.36)

	// Angled front & rear track runs
	mtnkAddTrackBand(tracks, f, xCenter, trackW, beltT,
		mtnkVec3{0, beltT * 0.5, zBotFront},
		mtnkVec3{0, ySprocket, zFront - beltT*0.5})
	mtnkAddTrackBand(tracks, f, xCenter, trackW, beltT,
		mtnkVec3{0, ySprocket, zFront - beltT*0.5},
		mtnkVec3{0, trackH - beltT*0.5, zFront - trackH*0.22})
	mtnkAddTrackBand(tracks, f, xCenter, trackW, beltT,
		mtnkVec3{0, beltT * 0.5, zBotRear},
		mtnkVec3{0, ySprocket, zRear + beltT*0.5})
	mtnkAddTrackBand(tracks, f, xCenter, trackW, beltT,
		mtnkVec3{0, ySprocket, zRear + beltT*0.5},
		mtnkVec3{0, trackH - beltT*0.5, zRear + trackH*0.22})

	// Subtle inner track housing spine connecting suspension arms.
	innerSign := 1.0
	if xCenter > 0 {
		innerSign = -1.0
	}
	spineX := xCenter + innerSign*trackW*0.30
	mtnkAddExtrudedYZ(tracks, f, spineX-trackW*0.14, spineX+trackW*0.14, [][2]float64{
		{beltT * 1.4, zBotRear + 0.08},
		{beltT * 1.4, zBotFront - 0.08},
		{trackH - beltT*1.4, zFront - trackH*0.28},
		{trackH - beltT*1.4, zRear + trackH*0.28},
	})
	_ = outerProfile

	// Road wheels resting on bottom track run.
	wheelX0 := x0 + trackW*0.08
	wheelX1 := x1 - trackW*0.08
	hubX0 := x0 + trackW*0.02
	hubX1 := x1 - trackW*0.02
	wheelY := beltT + roadR
	for i := 0; i < wheelCount; i++ {
		t := 0.5
		if wheelCount > 1 {
			t = float64(i) / float64(wheelCount-1)
		}
		wz := zBotRear + roadR*0.75 + t*((zBotFront-roadR*0.75)-(zBotRear+roadR*0.75))
		// Rubber rim
		mtnkAddCylinder(tracks, f, mtnkVec3{wheelX0, wheelY, wz}, mtnkVec3{wheelX1, wheelY, wz}, roadR, roadR, segs, true, true)
		// Steel hubcap
		mtnkAddCylinder(gun, f, mtnkVec3{hubX0, wheelY, wz}, mtnkVec3{hubX1, wheelY, wz}, roadR*0.44, roadR*0.44, segs, true, true)
	}

	// Front idler wheel & rear drive sprocket.
	zIdler := zFront - sprocketR - beltT*0.6
	zSprocket := zRear + sprocketR + beltT*0.6
	mtnkAddCylinder(tracks, f, mtnkVec3{wheelX0, ySprocket, zIdler}, mtnkVec3{wheelX1, ySprocket, zIdler}, sprocketR*0.92, sprocketR*0.92, segs, true, true)
	mtnkAddCylinder(gun, f, mtnkVec3{hubX0, ySprocket, zIdler}, mtnkVec3{hubX1, ySprocket, zIdler}, sprocketR*0.48, sprocketR*0.48, segs, true, true)

	mtnkAddCylinder(gun, f, mtnkVec3{wheelX0, ySprocket, zSprocket}, mtnkVec3{wheelX1, ySprocket, zSprocket}, sprocketR*0.95, sprocketR*0.95, segs, true, true)
	mtnkAddCylinder(tracks, f, mtnkVec3{hubX0, ySprocket, zSprocket}, mtnkVec3{hubX1, ySprocket, zSprocket}, sprocketR*0.52, sprocketR*0.52, segs, true, true)

	// Return rollers along upper run.
	rollerR := trackH * 0.11
	rollerY := trackH - beltT - rollerR
	rollerCount := 3
	if wheelCount >= 7 {
		rollerCount = 4
	}
	for i := 0; i < rollerCount; i++ {
		t := float64(i+1) / float64(rollerCount+1)
		rz := zSprocket + t*(zIdler-zSprocket)
		mtnkAddCylinder(gun, f, mtnkVec3{wheelX0, rollerY, rz}, mtnkVec3{wheelX1, rollerY, rz}, rollerR, rollerR, max(8, segs/2), true, true)
	}

	// Track grouser cleats along top & bottom runs for silhouette richness.
	cleatCount := max(10, wheelCount*3)
	for i := 0; i < cleatCount; i++ {
		t := float64(i) / float64(cleatCount-1)
		cz := (zRear + trackH*0.26) + t*((zFront-trackH*0.26)-(zRear+trackH*0.26))
		mtnkAddBox(tracks, f, xCenter, trackH+0.012, cz, trackW*0.96, 0.024, 0.045)
	}
}

// mtnkAddTrackBand connects two YZ points with a thick slab of width trackW centered at xCenter.
func mtnkAddTrackBand(m *mtnkSubmesh, f mtnkFrame, xCenter, trackW, thick float64, a, b mtnkVec3) {
	dy := b.y - a.y
	dz := b.z - a.z
	l := math.Hypot(dy, dz)
	if l <= 1e-6 {
		return
	}
	ny := -dz / l * (thick * 0.5)
	nz := dy / l * (thick * 0.5)
	pts := [][2]float64{
		{a.y - ny, a.z - nz},
		{b.y - ny, b.z - nz},
		{b.y + ny, b.z + nz},
		{a.y + ny, a.z + nz},
	}
	mtnkAddExtrudedYZ(m, f, xCenter-trackW*0.5, xCenter+trackW*0.5, pts)
}

// mtnkAddSmokeLaunchers adds a bank of 4 angled smoke grenade dischargers on turret side cheeks.
func mtnkAddSmokeLaunchers(gun *mtnkSubmesh, tf mtnkFrame, sideX, baseY, baseZ, scale float64, segs int) {
	sign := 1.0
	if sideX < 0 {
		sign = -1.0
	}
	mtnkAddBox(gun, tf, sideX, baseY, baseZ, 0.08*scale, 0.14*scale, 0.24*scale)
	for i := 0; i < 4; i++ {
		offZ := (float64(i) - 1.5) * 0.062 * scale
		p0 := mtnkVec3{sideX + sign*0.03*scale, baseY, baseZ + offZ}
		p1 := mtnkVec3{sideX + sign*0.18*scale, baseY + 0.16*scale, baseZ + offZ + 0.18*scale}
		mtnkAddCylinder(gun, tf, p0, p1, 0.026*scale, 0.028*scale, max(8, segs/2), true, true)
	}
}

// mtnkBuildMBT builds a modern main battle tank (low angled composite hull, side skirts, angular turret, smoothbore gun with bore evacuator).
func mtnkBuildMBT(cfg mtnkNormalizedOpts, rng *mtnkRNG, armor, tracks, gun, emissive *mtnkSubmesh) {
	L, W, H := cfg.length, cfg.width, cfg.height
	wf := mtnkWorldFrame()
	segs := cfg.segments

	trackW := W * 0.18
	trackH := H * 0.38
	trackX := W*0.5 - trackW*0.5
	zRear := -L * 0.48
	zFront := L * 0.48

	// Left & right continuous caterpillar tracks.
	for _, sign := range []float64{-1, 1} {
		mtnkAddTrackAssembly(tracks, gun, wf, sign*trackX, trackW, trackH, zRear, zFront, cfg.wheelCount, segs)
	}

	// Low-profile angled composite armor hull.
	hullHalfW := W*0.5 - trackW*0.92
	hullBotY := trackH * 0.42
	hullMidY := trackH * 1.02
	hullTopY := H * 0.54
	hullProfile := [][2]float64{
		{hullBotY, -L * 0.46},
		{hullBotY, L * 0.36},
		{hullMidY, L * 0.50}, // sharp nose beak
		{hullTopY, L * 0.26}, // steeply sloped upper glacis
		{hullTopY, -L * 0.42},
		{hullTopY * 0.88, -L * 0.50},
	}
	mtnkAddExtrudedYZ(armor, wf, -hullHalfW, hullHalfW, hullProfile)

	// Upper sponsons & sloped composite side skirts shielding upper tracks.
	skirtTopY := hullTopY * 0.96
	skirtBotY := trackH * 0.54
	for _, sign := range []float64{-1, 1} {
		// Upper fender deck over tracks
		fenderCenterX := sign * (W*0.5 - trackW*0.52)
		mtnkAddBox(armor, wf, fenderCenterX, (hullMidY+skirtTopY)*0.5, -L*0.01, trackW*1.06, skirtTopY-hullMidY, L*0.95)

		// Sloped segmented side skirt panels
		panels := 6
		panelL := (L * 0.92) / float64(panels)
		for p := 0; p < panels; p++ {
			pz := -L*0.46 + (float64(p)+0.5)*panelL
			jitter := (rng.Float64() - 0.5) * 0.004
			px := sign * (W*0.5 + 0.015 + jitter)
			mtnkAddBox(armor, wf, px, (skirtBotY+skirtTopY)*0.5, pz, 0.045, skirtTopY-skirtBotY, panelL*0.94)
		}
	}

	// Rear engine deck louvers & exhaust grilles.
	for i := 0; i < 6; i++ {
		lz := -L*0.18 - float64(i)*(L*0.045)
		mtnkAddBox(gun, wf, 0, hullTopY+0.018, lz, hullHalfW*1.45, 0.036, L*0.024)
	}
	// Rear exhaust outlets & tail lights.
	for _, sign := range []float64{-1, 1} {
		mtnkAddBox(gun, wf, sign*hullHalfW*0.62, hullTopY*0.72, -L*0.495, hullHalfW*0.34, hullTopY*0.22, 0.08)
		mtnkAddBox(emissive, wf, sign*(W*0.42), hullTopY*0.86, -L*0.485, 0.10, 0.06, 0.05)
	}

	// Front armored headlights & driver periscope.
	for _, sign := range []float64{-1, 1} {
		lx := sign * (W * 0.36)
		mtnkAddBox(gun, wf, lx, hullMidY+0.07, L*0.44, 0.16, 0.11, 0.14)
		mtnkAddBox(emissive, wf, lx, hullMidY+0.07, L*0.51, 0.11, 0.07, 0.03)
	}
	mtnkAddBox(emissive, wf, 0, hullTopY+0.035, L*0.24, 0.24, 0.045, 0.08)

	// Angular modern composite turret (rotated by turretYaw).
	turretPivot := mtnkVec3{0, hullTopY, L * 0.03}
	tf := mtnkYawFrame(turretPivot, cfg.turretYaw)
	turretH := H * 0.34
	turretW := W * 0.68
	turretFront := L * 0.28
	turretRear := -L * 0.34

	botTurret := [][2]float64{
		{-turretW * 0.26, turretFront},
		{turretW * 0.26, turretFront},
		{turretW * 0.50, turretFront * 0.18},
		{turretW * 0.44, turretRear},
		{-turretW * 0.44, turretRear},
		{-turretW * 0.50, turretFront * 0.18},
	}
	topTurret := [][2]float64{
		{-turretW * 0.18, turretFront * 0.72},
		{turretW * 0.18, turretFront * 0.72},
		{turretW * 0.40, turretFront * 0.10},
		{turretW * 0.36, turretRear * 0.92},
		{-turretW * 0.36, turretRear * 0.92},
		{-turretW * 0.40, turretFront * 0.10},
	}
	mtnkAddLoftedXZ(armor, tf, 0.02, turretH, botTurret, topTurret)

	// Turret bustle storage rack at rear.
	mtnkAddBox(gun, tf, 0, turretH*0.58, turretRear-L*0.055, turretW*0.66, turretH*0.44, L*0.11)

	// Commander cupola + emissive periscope ring + loader hatch.
	cupolaR := W * 0.10
	cupolaH := H * 0.11
	mtnkAddCylinder(armor, tf, mtnkVec3{turretW * 0.20, turretH, -L * 0.04}, mtnkVec3{turretW * 0.20, turretH + cupolaH, -L * 0.04}, cupolaR, cupolaR*0.92, segs, true, true)
	mtnkAddCylinder(emissive, tf, mtnkVec3{turretW * 0.20, turretH + cupolaH*0.35, -L * 0.04}, mtnkVec3{turretW * 0.20, turretH + cupolaH*0.62, -L * 0.04}, cupolaR*1.01, cupolaR*0.99, segs, false, false)
	// Loader hatch
	mtnkAddCylinder(gun, tf, mtnkVec3{-turretW * 0.20, turretH, -L * 0.06}, mtnkVec3{-turretW * 0.20, turretH + 0.06, -L * 0.06}, cupolaR*0.85, cupolaR*0.82, segs, true, true)

	// Gunner thermal sight housing (front-right turret roof).
	mtnkAddBox(armor, tf, turretW*0.24, turretH+0.09, turretFront*0.36, 0.26, 0.18, 0.30)
	mtnkAddBox(emissive, tf, turretW*0.24, turretH+0.09, turretFront*0.36+0.155, 0.18, 0.10, 0.02)

	// Smoke grenade launchers on left and right turret cheeks.
	scale := H / 2.4
	mtnkAddSmokeLaunchers(gun, tf, turretW*0.46, turretH*0.58, turretFront*0.22, scale, segs)
	mtnkAddSmokeLaunchers(gun, tf, -turretW*0.46, turretH*0.58, turretFront*0.22, scale, segs)

	// Whip antenna rising from rear-left turret roof (deterministic subtle lean from seed).
	antLeanX := (rng.Float64() - 0.5) * 0.12
	antLeanZ := -0.08 - rng.Float64()*0.10
	antBase := mtnkVec3{-turretW * 0.30, turretH, turretRear * 0.72}
	antTip := mtnkVec3{antBase.x + antLeanX, turretH + H*0.48, antBase.z + antLeanZ}
	mtnkAddCylinder(gun, tf, antBase, antTip, 0.018*scale, 0.005*scale, max(6, segs/3), true, true)

	// Mantlet & smoothbore main cannon (pitched by barrelPitch).
	mantletPos := mtnkVec3{0, turretH * 0.52, turretFront * 0.88}
	gf := tf.pitchChild(mantletPos, cfg.barrelPitch)
	mtnkAddBox(gun, gf, 0, 0, 0, turretW*0.24, turretH*0.40, 0.34*scale)

	bLen := cfg.barrelLength
	rBase := 0.092 * scale
	rTip := 0.068 * scale
	// Main smoothbore tube
	mtnkAddCylinder(gun, gf, mtnkVec3{0, 0, 0.12 * scale}, mtnkVec3{0, 0, bLen}, rBase, rTip, segs, true, true)
	// Bore evacuator (fume extractor) around 38%..56% along barrel
	mtnkAddCylinder(armor, gf, mtnkVec3{0, 0, bLen * 0.36}, mtnkVec3{0, 0, bLen * 0.40}, rBase*0.92, rBase*1.48, segs, false, false)
	mtnkAddCylinder(armor, gf, mtnkVec3{0, 0, bLen * 0.40}, mtnkVec3{0, 0, bLen * 0.55}, rBase*1.48, rBase*1.46, segs, false, false)
	mtnkAddCylinder(armor, gf, mtnkVec3{0, 0, bLen * 0.55}, mtnkVec3{0, 0, bLen * 0.59}, rBase*1.46, rBase*0.88, segs, false, false)
	// Muzzle reference collar
	mtnkAddCylinder(gun, gf, mtnkVec3{0, 0, bLen * 0.94}, mtnkVec3{0, 0, bLen}, rTip*1.16, rTip*1.14, segs, true, true)
}

// mtnkBuildWW2 builds a classic WWII cast-armor medium tank (high hull, rounded turret, muzzle-braked cannon, engine louvers, external fuel drums).
func mtnkBuildWW2(cfg mtnkNormalizedOpts, rng *mtnkRNG, armor, tracks, gun, emissive *mtnkSubmesh) {
	L, W, H := cfg.length, cfg.width, cfg.height
	wf := mtnkWorldFrame()
	segs := cfg.segments
	scale := H / 2.4

	trackW := W * 0.17
	trackH := H * 0.34
	trackX := W*0.5 - trackW*0.5
	zRear := -L * 0.47
	zFront := L * 0.47

	for _, sign := range []float64{-1, 1} {
		mtnkAddTrackAssembly(tracks, gun, wf, sign*trackX, trackW, trackH, zRear, zFront, cfg.wheelCount, segs)
	}

	// Higher riveted/cast-armor hull with sloped glacis & rounded transmission housing.
	hullHalfW := W*0.5 - trackW*0.90
	hullBotY := trackH * 0.40
	hullMidY := trackH * 1.15
	hullTopY := H * 0.58
	hullProfile := [][2]float64{
		{hullBotY, -L * 0.46},
		{hullBotY, L * 0.38},
		{hullMidY, L * 0.48},
		{hullTopY, L * 0.24},
		{hullTopY, -L * 0.42},
		{hullTopY * 0.78, -L * 0.48},
	}
	mtnkAddExtrudedYZ(armor, wf, -hullHalfW, hullHalfW, hullProfile)

	// Rounded cast nose transmission housing across front.
	mtnkAddCylinder(armor, wf, mtnkVec3{-hullHalfW * 0.98, hullMidY * 0.78, L * 0.42}, mtnkVec3{hullHalfW * 0.98, hullMidY * 0.78, L * 0.42}, trackH*0.36, trackH*0.36, segs, true, true)

	// Narrow sheet-metal fenders over tracks (classic open-track WW2 silhouette).
	for _, sign := range []float64{-1, 1} {
		fx := sign * (W*0.5 - trackW*0.50)
		mtnkAddBox(armor, wf, fx, trackH+0.05, 0, trackW*1.08, 0.05, L*0.92)
		// Rivet strip along hull side
		for r := 0; r < 8; r++ {
			rz := -L*0.36 + float64(r)*(L*0.09)
			jitter := (rng.Float64() - 0.5) * 0.004
			mtnkAddBox(gun, wf, sign*(hullHalfW+0.012), hullTopY-0.06+jitter, rz, 0.025, 0.025, 0.025)
		}
	}

	// Bow machine gun ball mount on front glacis.
	mtnkAddDome(gun, wf, mtnkVec3{hullHalfW * 0.42, hullMidY + 0.14, L * 0.34}, 0.11*scale, 0.11*scale, 0.11*scale, max(8, segs/2), 4, true)
	mtnkAddCylinder(gun, wf, mtnkVec3{hullHalfW * 0.42, hullMidY + 0.14, L * 0.36}, mtnkVec3{hullHalfW * 0.42, hullMidY + 0.16, L * 0.49}, 0.024*scale, 0.020*scale, max(8, segs/2), true, true)

	// Rear engine deck louvers & twin exhausts.
	for i := 0; i < 7; i++ {
		lz := -L*0.16 - float64(i)*(L*0.038)
		mtnkAddBox(gun, wf, 0, hullTopY+0.022, lz, hullHalfW*1.32, 0.044, L*0.020)
	}
	for _, sign := range []float64{-1, 1} {
		mtnkAddCylinder(gun, wf, mtnkVec3{sign * hullHalfW * 0.45, hullTopY * 0.80, -L * 0.46}, mtnkVec3{sign * hullHalfW * 0.45, hullTopY * 0.72, -L * 0.54}, 0.055*scale, 0.050*scale, max(8, segs/2), true, true)
	}

	// Dual cylindrical external fuel drums mounted at rear hull flanks.
	drumR := H * 0.11
	drumL := L * 0.22
	for _, sign := range []float64{-1, 1} {
		dx := sign * (W*0.5 - trackW*0.42)
		dy := trackH + 0.07 + drumR
		mtnkAddCylinder(armor, wf, mtnkVec3{dx, dy, -L * 0.42}, mtnkVec3{dx, dy, -L*0.42 + drumL}, drumR, drumR, segs, true, true)
		// Mounting straps
		for _, off := range []float64{0.25, 0.75} {
			sz := -L*0.42 + drumL*off
			mtnkAddCylinder(gun, wf, mtnkVec3{dx, dy, sz - 0.02}, mtnkVec3{dx, dy, sz + 0.02}, drumR*1.04, drumR*1.04, segs, false, false)
		}
	}

	// Twin round armored headlights & rear blackout light.
	for _, sign := range []float64{-1, 1} {
		hx := sign * (W * 0.34)
		mtnkAddCylinder(gun, wf, mtnkVec3{hx, trackH + 0.15, L * 0.40}, mtnkVec3{hx, trackH + 0.15, L * 0.46}, 0.075*scale, 0.075*scale, max(8, segs/2), true, true)
		mtnkAddCylinder(emissive, wf, mtnkVec3{hx, trackH + 0.15, L * 0.46}, mtnkVec3{hx, trackH + 0.15, L * 0.475}, 0.058*scale, 0.055*scale, max(8, segs/2), false, true)
	}
	mtnkAddBox(emissive, wf, -hullHalfW*0.75, hullTopY*0.86, -L*0.48, 0.08, 0.06, 0.04)

	// Cast-armor rounded turret (cylindrical base + domed crown).
	turretPivot := mtnkVec3{0, hullTopY, L * 0.04}
	tf := mtnkYawFrame(turretPivot, cfg.turretYaw)
	turretH := H * 0.30
	turretRx := W * 0.27
	turretRz := L * 0.19

	// Tapered cylindrical turret collar
	mtnkAddCylinder(armor, tf, mtnkVec3{0, 0.01, 0}, mtnkVec3{0, turretH * 0.56, 0}, turretRx*1.02, turretRx*0.94, segs, true, true)
	// Rounded cast dome crown
	mtnkAddDome(armor, tf, mtnkVec3{0, turretH * 0.54, -L * 0.01}, turretRx*0.96, turretH*0.50, turretRz*1.05, segs, max(5, segs/3), false)
	// Rear turret bustle extension
	mtnkAddBox(armor, tf, 0, turretH*0.42, -turretRz*0.85, turretRx*1.12, turretH*0.58, turretRz*0.72)

	// Raised commander cupola with hatch & vision slits.
	cupR := W * 0.095
	cupH := H * 0.12
	mtnkAddCylinder(armor, tf, mtnkVec3{-turretRx * 0.24, turretH * 0.88, -turretRz * 0.25}, mtnkVec3{-turretRx * 0.24, turretH*0.88 + cupH, -turretRz * 0.25}, cupR, cupR*0.95, segs, true, true)
	mtnkAddCylinder(emissive, tf, mtnkVec3{-turretRx * 0.24, turretH*0.88 + cupH*0.42, -turretRz * 0.25}, mtnkVec3{-turretRx * 0.24, turretH*0.88 + cupH*0.64, -turretRz * 0.25}, cupR*1.01, cupR*1.0, segs, false, false)

	// Rounded mantlet + muzzle-braked cannon.
	mantletPos := mtnkVec3{0, turretH * 0.48, turretRx * 0.92}
	gf := tf.pitchChild(mantletPos, cfg.barrelPitch)
	mtnkAddCylinder(armor, gf, mtnkVec3{-turretRx * 0.42, 0, 0}, mtnkVec3{turretRx * 0.42, 0, 0}, turretH*0.30, turretH*0.30, segs, true, true)

	bLen := cfg.barrelLength
	rBase := 0.082 * scale
	rTip := 0.058 * scale
	mtnkAddCylinder(gun, gf, mtnkVec3{0, 0, 0.08 * scale}, mtnkVec3{0, 0, bLen * 0.88}, rBase, rTip, segs, true, true)
	// Distinctive WW2 baffled muzzle brake
	mtnkAddBox(gun, gf, 0, 0, bLen*0.94, rTip*3.1, rTip*2.3, bLen*0.12)
	mtnkAddCylinder(gun, gf, mtnkVec3{0, 0, bLen * 0.87}, mtnkVec3{0, 0, bLen * 1.00}, rTip*1.25, rTip*1.25, segs, true, true)
	// Coaxial MG barrel
	mtnkAddCylinder(gun, gf, mtnkVec3{turretRx * 0.24, 0, 0.05 * scale}, mtnkVec3{turretRx * 0.24, 0, 0.48 * scale}, 0.022*scale, 0.018*scale, max(6, segs/3), true, true)
}

// mtnkBuildHeavy builds a wide super-heavy double-tracked siege tank with twin heavy cannon barrels, reactive armor blocks, and armored sponsons.
func mtnkBuildHeavy(cfg mtnkNormalizedOpts, rng *mtnkRNG, armor, tracks, gun, emissive *mtnkSubmesh) {
	L, W, H := cfg.length, cfg.width, cfg.height
	wf := mtnkWorldFrame()
	segs := cfg.segments
	scale := H / 2.4

	// Double-tracked suspension: twin parallel caterpillar treads on each side (4 track loops total).
	subTrackW := W * 0.115
	trackGap := W * 0.032
	trackH := H * 0.36
	outerTrackX := W*0.5 - subTrackW*0.5
	innerTrackX := outerTrackX - subTrackW - trackGap
	zRear := -L * 0.49
	zFront := L * 0.49

	for _, sign := range []float64{-1, 1} {
		mtnkAddTrackAssembly(tracks, gun, wf, sign*outerTrackX, subTrackW, trackH, zRear, zFront, cfg.wheelCount, segs)
		mtnkAddTrackAssembly(tracks, gun, wf, sign*innerTrackX, subTrackW, trackH, zRear, zFront, cfg.wheelCount, segs)
		// Heavy armored track fender covering both parallel tracks.
		fenderW := subTrackW*2 + trackGap + 0.08
		fenderCenterX := sign * (W*0.5 - fenderW*0.5)
		mtnkAddBox(armor, wf, fenderCenterX, trackH+0.07, 0, fenderW, 0.14, L*0.97)
	}

	// Wide, fortress-like stepped hull.
	hullHalfW := W*0.5 - (subTrackW*2+trackGap)*0.78
	hullBotY := trackH * 0.44
	hullTopY := H * 0.56
	hullProfile := [][2]float64{
		{hullBotY, -L * 0.48},
		{hullBotY, L * 0.40},
		{trackH * 1.12, L * 0.50},
		{hullTopY, L * 0.28},
		{hullTopY, -L * 0.44},
		{hullTopY * 0.82, -L * 0.50},
	}
	mtnkAddExtrudedYZ(armor, wf, -hullHalfW, hullHalfW, hullProfile)

	// Heavy front dozer/ram bumper bar.
	mtnkAddBox(gun, wf, 0, hullBotY+0.12, L*0.49, W*0.86, 0.24, 0.14)

	// Reactive armor (ERA) blocks tiled across front glacis.
	eraCols := 5
	eraW := (hullHalfW * 1.72) / float64(eraCols)
	for c := 0; c < eraCols; c++ {
		ex := -hullHalfW*0.86 + (float64(c)+0.5)*eraW
		jitter := (rng.Float64() - 0.5) * 0.012
		mtnkAddBox(gun, wf, ex, (trackH*1.12+hullTopY)*0.5+0.03+jitter, L*0.39, eraW*0.86, 0.14, 0.16)
	}

	// Armored side sponsons on left & right flanks with stub heavy autocannons.
	sponsonW := W * 0.13
	sponsonH := H * 0.24
	sponsonL := L * 0.26
	for _, sign := range []float64{-1, 1} {
		sx := sign * (W*0.5 + sponsonW*0.35)
		sy := trackH + 0.14 + sponsonH*0.45
		mtnkAddBox(armor, wf, sx, sy, L*0.04, sponsonW, sponsonH, sponsonL)
		// Sponson gun barrel pointing forward
		mtnkAddCylinder(gun, wf, mtnkVec3{sx, sy, L*0.04 + sponsonL*0.45}, mtnkVec3{sx, sy, L*0.04 + sponsonL*0.45 + L*0.18}, 0.048*scale, 0.040*scale, max(8, segs/2), true, true)
		// Sponson sensor slit
		mtnkAddBox(emissive, wf, sx, sy+sponsonH*0.28, L*0.04+sponsonL*0.51, sponsonW*0.55, 0.045, 0.025)
	}

	// Rear heavy radiator louvers & twin armored exhaust stacks.
	for i := 0; i < 6; i++ {
		lz := -L*0.18 - float64(i)*(L*0.044)
		mtnkAddBox(gun, wf, 0, hullTopY+0.025, lz, hullHalfW*1.55, 0.05, L*0.026)
	}
	for _, sign := range []float64{-1, 1} {
		mtnkAddBox(gun, wf, sign*hullHalfW*0.72, hullTopY+0.12, -L*0.40, 0.18*scale, 0.26*scale, 0.24*scale)
		mtnkAddBox(emissive, wf, sign*(W*0.38), trackH+0.16, L*0.485, 0.14, 0.08, 0.03)
		mtnkAddBox(emissive, wf, sign*(W*0.38), trackH+0.16, -L*0.485, 0.12, 0.06, 0.03)
	}

	// Massive wide super-heavy siege turret.
	turretPivot := mtnkVec3{0, hullTopY, L * 0.02}
	tf := mtnkYawFrame(turretPivot, cfg.turretYaw)
	turretH := H * 0.36
	turretW := W * 0.72
	turretFront := L * 0.25
	turretRear := -L * 0.34

	botTurret := [][2]float64{
		{-turretW * 0.36, turretFront},
		{turretW * 0.36, turretFront},
		{turretW * 0.50, turretFront * 0.20},
		{turretW * 0.48, turretRear},
		{-turretW * 0.48, turretRear},
		{-turretW * 0.50, turretFront * 0.20},
	}
	topTurret := [][2]float64{
		{-turretW * 0.30, turretFront * 0.82},
		{turretW * 0.30, turretFront * 0.82},
		{turretW * 0.42, turretFront * 0.14},
		{turretW * 0.40, turretRear * 0.94},
		{-turretW * 0.40, turretRear * 0.94},
		{-turretW * 0.42, turretFront * 0.14},
	}
	mtnkAddLoftedXZ(armor, tf, 0.02, turretH, botTurret, topTurret)

	// Reactive armor blocks along turret sides.
	for _, sign := range []float64{-1, 1} {
		for b := 0; b < 4; b++ {
			bz := turretRear*0.65 + float64(b)*(L*0.13)
			mtnkAddBox(gun, tf, sign*(turretW*0.475), turretH*0.48, bz, 0.08, turretH*0.42, L*0.105)
		}
	}

	// Twin commander cupolas + emissive vision blocks.
	for _, sign := range []float64{-1, 1} {
		cx := sign * turretW * 0.22
		mtnkAddCylinder(armor, tf, mtnkVec3{cx, turretH, -L * 0.06}, mtnkVec3{cx, turretH + H*0.08, -L * 0.06}, W*0.085, W*0.080, segs, true, true)
		mtnkAddBox(emissive, tf, cx, turretH+H*0.05, -L*0.06+W*0.082, 0.14, 0.045, 0.025)
	}

	// Twin heavy siege cannon barrels!
	mantletPos := mtnkVec3{0, turretH * 0.52, turretFront * 0.90}
	gf := tf.pitchChild(mantletPos, cfg.barrelPitch)
	mtnkAddBox(gun, gf, 0, 0, 0, turretW*0.54, turretH*0.44, 0.42*scale)

	bLen := cfg.barrelLength
	rBase := 0.115 * scale
	rTip := 0.088 * scale
	sep := turretW * 0.145
	for _, sign := range []float64{-1, 1} {
		bx := sign * sep
		// Armored recoil sleeve
		mtnkAddCylinder(armor, gf, mtnkVec3{bx, 0, 0.08 * scale}, mtnkVec3{bx, 0, bLen * 0.34}, rBase*1.38, rBase*1.28, segs, true, true)
		// Main heavy barrel
		mtnkAddCylinder(gun, gf, mtnkVec3{bx, 0, bLen * 0.30}, mtnkVec3{bx, 0, bLen * 0.90}, rBase, rTip, segs, true, true)
		// Reinforced siege muzzle brake
		mtnkAddBox(gun, gf, bx, 0, bLen*0.94, rTip*2.9, rTip*2.4, bLen*0.12)
	}
}

// mtnkBuildHover builds a sleek sci-fi grav-tank with angled repulsor thruster pods underneath, plasma railgun turret, and glowing cyan vent strips.
func mtnkBuildHover(cfg mtnkNormalizedOpts, rng *mtnkRNG, armor, tracks, gun, emissive *mtnkSubmesh) {
	L, W, H := cfg.length, cfg.width, cfg.height
	wf := mtnkWorldFrame()
	segs := cfg.segments
	scale := H / 2.4

	// Grounded repulsor thruster pods underneath the hull (bottom lip at y = 0 for clean grounding).
	podBaseY := 0.0
	podTopY := H * 0.24
	podPairs := max(2, cfg.wheelCount/2)
	if podPairs > 4 {
		podPairs = 4
	}
	podSpanZ := L * 0.68
	podL := (podSpanZ / float64(podPairs)) * 0.78
	podW := W * 0.20

	for _, sign := range []float64{-1, 1} {
		for p := 0; p < podPairs; p++ {
			t := 0.5
			if podPairs > 1 {
				t = float64(p) / float64(podPairs-1)
			}
			pz := -L*0.34 + t*podSpanZ
			px := sign * (W*0.5 - podW*0.62)
			// Angled outer thruster cowling (dark metallic track material).
			botPod := [][2]float64{
				{px - podW*0.42, pz - podL*0.44},
				{px + podW*0.42, pz - podL*0.44},
				{px + podW*0.42, pz + podL*0.44},
				{px - podW*0.42, pz + podL*0.44},
			}
			topPod := [][2]float64{
				{px - podW*0.54, pz - podL*0.52},
				{px + podW*0.54, pz - podL*0.52},
				{px + podW*0.54, pz + podL*0.52},
				{px - podW*0.54, pz + podL*0.52},
			}
			mtnkAddLoftedXZ(tracks, wf, podBaseY+0.02, podTopY, botPod, topPod)
			// Glowing cyan repulsor emitter core at bottom of pod (y = 0 .. 0.04).
			mtnkAddBox(emissive, wf, px, podBaseY+0.02, pz, podW*0.68, 0.04, podL*0.72)
		}
	}

	// Sleek angular sci-fi grav-hull suspended above the thruster pods.
	hullBotY := podTopY * 0.92
	hullMidY := H * 0.42
	hullTopY := H * 0.56

	botHull := [][2]float64{
		{-W * 0.20, L * 0.48},
		{W * 0.20, L * 0.48},
		{W * 0.48, L * 0.14},
		{W * 0.46, -L * 0.36},
		{W * 0.26, -L * 0.50},
		{-W * 0.26, -L * 0.50},
		{-W * 0.46, -L * 0.36},
		{-W * 0.48, L * 0.14},
	}
	midHull := [][2]float64{
		{-W * 0.26, L * 0.52},
		{W * 0.26, L * 0.52},
		{W * 0.52, L * 0.16},
		{W * 0.50, -L * 0.34},
		{W * 0.30, -L * 0.50},
		{-W * 0.30, -L * 0.50},
		{-W * 0.50, -L * 0.34},
		{-W * 0.52, L * 0.16},
	}
	topHull := [][2]float64{
		{-W * 0.18, L * 0.36},
		{W * 0.18, L * 0.36},
		{W * 0.38, L * 0.08},
		{W * 0.36, -L * 0.34},
		{W * 0.22, -L * 0.46},
		{-W * 0.22, -L * 0.46},
		{-W * 0.36, -L * 0.34},
		{-W * 0.38, L * 0.08},
	}
	mtnkAddLoftedXZ(armor, wf, hullBotY, hullMidY, botHull, midHull)
	mtnkAddLoftedXZ(armor, wf, hullMidY, hullTopY, midHull, topHull)

	// Glowing cyan vent strips along hull flanks & rear propulsion grilles.
	for _, sign := range []float64{-1, 1} {
		// Side glowing cyan channel
		mtnkAddBox(emissive, wf, sign*(W*0.49), hullMidY+0.02, -L*0.08, 0.05, 0.065, L*0.46)
		// Forward nose sensor blade glow
		mtnkAddBox(emissive, wf, sign*(W*0.20), hullMidY+0.03, L*0.46, 0.09, 0.045, 0.16)
		// Rear thrust nozzle cowling + cyan core
		nx := sign * W * 0.18
		mtnkAddBox(tracks, wf, nx, hullMidY+0.02, -L*0.49, W*0.18, H*0.13, 0.12)
		mtnkAddBox(emissive, wf, nx, hullMidY+0.02, -L*0.545, W*0.14, H*0.09, 0.03)
		// Swept rear stabilizer fins
		jitter := (rng.Float64() - 0.5) * 0.01
		mtnkAddBox(gun, wf, sign*(W*0.36), hullTopY+0.09+jitter, -L*0.38, 0.05, 0.20, L*0.18)
	}

	// Sleek angular plasma railgun turret.
	turretPivot := mtnkVec3{0, hullTopY, -L * 0.02}
	tf := mtnkYawFrame(turretPivot, cfg.turretYaw)
	turretH := H * 0.30
	turretW := W * 0.62
	turretFront := L * 0.26
	turretRear := -L * 0.32

	botTurret := [][2]float64{
		{-turretW * 0.20, turretFront},
		{turretW * 0.20, turretFront},
		{turretW * 0.50, turretFront * 0.05},
		{turretW * 0.38, turretRear},
		{-turretW * 0.38, turretRear},
		{-turretW * 0.50, turretFront * 0.05},
	}
	topTurret := [][2]float64{
		{-turretW * 0.14, turretFront * 0.68},
		{turretW * 0.14, turretFront * 0.68},
		{turretW * 0.34, 0},
		{turretW * 0.26, turretRear * 0.88},
		{-turretW * 0.26, turretRear * 0.88},
		{-turretW * 0.34, 0},
	}
	mtnkAddLoftedXZ(armor, tf, 0.02, turretH, botTurret, topTurret)

	// Glowing cyan turret cheek strips & top sensor visor.
	for _, sign := range []float64{-1, 1} {
		mtnkAddBox(emissive, tf, sign*(turretW*0.40), turretH*0.48, -L*0.04, 0.04, 0.05, L*0.26)
	}
	mtnkAddBox(gun, tf, 0, turretH+0.07, -L*0.04, turretW*0.26, 0.12, L*0.16)
	mtnkAddBox(emissive, tf, 0, turretH+0.08, -L*0.04+L*0.082, turretW*0.20, 0.055, 0.025)

	// Plasma railgun assembly (twin parallel accelerator rails + glowing cyan plasma core).
	mantletPos := mtnkVec3{0, turretH * 0.48, turretFront * 0.80}
	gf := tf.pitchChild(mantletPos, cfg.barrelPitch)
	mtnkAddBox(gun, gf, 0, 0, 0, turretW*0.30, turretH*0.38, 0.36*scale)

	bLen := cfg.barrelLength
	railSep := 0.085 * scale
	railW := 0.055 * scale
	railH := 0.14 * scale
	for _, sign := range []float64{-1, 1} {
		// Left & right magnetic accelerator rails
		mtnkAddBox(gun, gf, sign*railSep, 0, bLen*0.50, railW, railH, bLen)
		// Armored outer shroud on rear half of railgun
		mtnkAddBox(armor, gf, sign*(railSep+railW*0.55), 0, bLen*0.26, railW*0.70, railH*1.25, bLen*0.48)
	}
	// Glowing cyan plasma accelerator core between rails
	mtnkAddBox(emissive, gf, 0, 0, bLen*0.48, railSep*0.72, railH*0.55, bLen*0.92)
	// Railgun magnetic focusing rings
	for i := 1; i <= 4; i++ {
		rz := bLen * (0.20 + float64(i)*0.17)
		mtnkAddBox(gun, gf, 0, 0, rz, railSep*2.55, railH*1.18, 0.07*scale)
	}
	_ = segs
}

// mtnkBuildIFV builds a compact armored infantry fighting vehicle with sloped glacis, autocannon turret, side missile pod, and rear troop ramp.
func mtnkBuildIFV(cfg mtnkNormalizedOpts, rng *mtnkRNG, armor, tracks, gun, emissive *mtnkSubmesh) {
	L, W, H := cfg.length, cfg.width, cfg.height
	wf := mtnkWorldFrame()
	segs := cfg.segments
	scale := H / 2.4

	trackW := W * 0.165
	trackH := H * 0.34
	trackX := W*0.5 - trackW*0.5
	zRear := -L * 0.47
	zFront := L * 0.47

	for _, sign := range []float64{-1, 1} {
		mtnkAddTrackAssembly(tracks, gun, wf, sign*trackX, trackW, trackH, zRear, zFront, cfg.wheelCount, segs)
	}

	// Taller boxy-sloped troop-carrier hull with steep front glacis and vertical rear troop compartment.
	hullHalfW := W*0.5 - trackW*0.88
	hullBotY := trackH * 0.40
	hullMidY := trackH * 1.04
	hullTopY := H * 0.64
	hullProfile := [][2]float64{
		{hullBotY, -L * 0.48},
		{hullBotY, L * 0.38},
		{hullMidY, L * 0.50}, // front nose
		{hullTopY, L * 0.20}, // long sloped glacis
		{hullTopY, -L * 0.46},
		{hullMidY, -L * 0.49},
	}
	mtnkAddExtrudedYZ(armor, wf, -hullHalfW, hullHalfW, hullProfile)

	// Sloped upper side armor & mudguard fenders.
	for _, sign := range []float64{-1, 1} {
		fx := sign * (W*0.5 - trackW*0.50)
		mtnkAddBox(armor, wf, fx, trackH+0.04, 0, trackW*1.06, 0.08, L*0.94)
		// Side vision ports / firing ports for infantry squad.
		for p := 0; p < 3; p++ {
			pz := -L*0.14 - float64(p)*(L*0.11)
			mtnkAddBox(gun, wf, sign*(hullHalfW+0.015), hullTopY*0.82, pz, 0.04, 0.09, 0.14)
		}
	}

	// Front amphibious trim vane & driver periscope hood.
	mtnkAddBox(gun, wf, 0, hullMidY+0.06, L*0.49, W*0.76, 0.14, 0.045)
	mtnkAddBox(armor, wf, -hullHalfW*0.42, hullTopY+0.05, L*0.14, 0.34*scale, 0.10*scale, 0.30*scale)
	mtnkAddBox(emissive, wf, -hullHalfW*0.42, hullTopY+0.06, L*0.14+0.155*scale, 0.24*scale, 0.045*scale, 0.02)

	// Front headlights.
	for _, sign := range []float64{-1, 1} {
		lx := sign * (W * 0.37)
		mtnkAddBox(gun, wf, lx, hullMidY+0.08, L*0.42, 0.15, 0.10, 0.14)
		mtnkAddBox(emissive, wf, lx, hullMidY+0.08, L*0.495, 0.10, 0.06, 0.025)
	}

	// Prominent rear troop boarding ramp with recessed panel frame, hinges & hydraulic struts.
	rampW := hullHalfW * 1.48
	rampH := (hullTopY - hullBotY) * 0.78
	rampY := hullBotY + rampH*0.5 + 0.06
	mtnkAddBox(armor, wf, 0, rampY, -L*0.495, rampW, rampH, 0.07)
	// Ramp door frame & recessed troop hatch
	mtnkAddBox(gun, wf, 0, rampY, -L*0.53, rampW*0.86, rampH*0.82, 0.03)
	mtnkAddBox(armor, wf, -rampW*0.16, rampY, -L*0.545, rampW*0.36, rampH*0.66, 0.03)
	// Bottom hinges & hydraulic struts + rear tail lights
	for _, sign := range []float64{-1, 1} {
		mtnkAddCylinder(gun, wf, mtnkVec3{sign * rampW * 0.36, hullBotY + 0.08, -L * 0.52}, mtnkVec3{sign * rampW * 0.36, hullBotY + 0.08, -L * 0.46}, 0.04*scale, 0.04*scale, max(6, segs/3), true, true)
		mtnkAddBox(emissive, wf, sign*(hullHalfW*0.86), hullTopY*0.88, -L*0.485, 0.09, 0.06, 0.03)
	}

	// Compact two-man autocannon turret.
	turretPivot := mtnkVec3{0, hullTopY, L * 0.02}
	tf := mtnkYawFrame(turretPivot, cfg.turretYaw)
	turretH := H * 0.28
	turretW := W * 0.50
	turretFront := L * 0.18
	turretRear := -L * 0.20

	botTurret := [][2]float64{
		{-turretW * 0.30, turretFront},
		{turretW * 0.30, turretFront},
		{turretW * 0.50, turretFront * 0.10},
		{turretW * 0.44, turretRear},
		{-turretW * 0.44, turretRear},
		{-turretW * 0.50, turretFront * 0.10},
	}
	topTurret := [][2]float64{
		{-turretW * 0.24, turretFront * 0.74},
		{turretW * 0.24, turretFront * 0.74},
		{turretW * 0.38, turretFront * 0.06},
		{turretW * 0.34, turretRear * 0.90},
		{-turretW * 0.34, turretRear * 0.90},
		{-turretW * 0.38, turretFront * 0.06},
	}
	mtnkAddLoftedXZ(armor, tf, 0.02, turretH, botTurret, topTurret)

	// Commander independent thermal viewer (emissive optic) & smoke launchers.
	mtnkAddCylinder(armor, tf, mtnkVec3{-turretW * 0.20, turretH, -L * 0.03}, mtnkVec3{-turretW * 0.20, turretH + H*0.09, -L * 0.03}, W*0.075, W*0.07, segs, true, true)
	mtnkAddBox(emissive, tf, -turretW*0.20, turretH+H*0.05, -L*0.03+W*0.072, 0.12, 0.05, 0.02)
	mtnkAddSmokeLaunchers(gun, tf, -turretW*0.44, turretH*0.55, turretFront*0.28, scale*0.82, segs)

	// Whip antenna on rear turret.
	antLean := (rng.Float64() - 0.5) * 0.10
	mtnkAddCylinder(gun, tf, mtnkVec3{-turretW * 0.28, turretH, turretRear * 0.75}, mtnkVec3{-turretW*0.28 + antLean, turretH + H*0.42, turretRear*0.75 - 0.08}, 0.015*scale, 0.004*scale, max(6, segs/3), true, true)

	// Side-mounted twin-tube ATGM missile launcher pod on right side of turret!
	podX := turretW*0.52 + 0.16*scale
	podY := turretH * 0.62
	podZ := -L * 0.02
	mtnkAddBox(gun, tf, turretW*0.48, podY, podZ, 0.16*scale, 0.12*scale, 0.18*scale) // mounting arm
	mtnkAddBox(armor, tf, podX, podY, podZ, 0.28*scale, 0.34*scale, L*0.22)
	// Twin missile launch tubes protruding slightly front & rear
	for _, dy := range []float64{-0.08 * scale, 0.08 * scale} {
		mtnkAddCylinder(gun, tf, mtnkVec3{podX, podY + dy, podZ - L*0.12}, mtnkVec3{podX, podY + dy, podZ + L*0.12}, 0.068*scale, 0.068*scale, max(8, segs/2), true, true)
	}

	// Rapid-fire autocannon (slender barrel with cooling shroud & flash suppressor).
	mantletPos := mtnkVec3{0, turretH * 0.50, turretFront * 0.86}
	gf := tf.pitchChild(mantletPos, cfg.barrelPitch)
	mtnkAddBox(gun, gf, 0, 0, 0, turretW*0.24, turretH*0.38, 0.28*scale)

	bLen := cfg.barrelLength * 0.68
	rBase := 0.056 * scale
	rTip := 0.036 * scale
	// Cooling shroud
	mtnkAddCylinder(armor, gf, mtnkVec3{0, 0, 0.06 * scale}, mtnkVec3{0, 0, bLen * 0.38}, rBase*1.32, rBase*1.12, segs, true, true)
	// Slender autocannon barrel
	mtnkAddCylinder(gun, gf, mtnkVec3{0, 0, bLen * 0.34}, mtnkVec3{0, 0, bLen * 0.92}, rBase*0.82, rTip, segs, true, true)
	// Flash suppressor
	mtnkAddCylinder(gun, gf, mtnkVec3{0, 0, bLen * 0.92}, mtnkVec3{0, 0, bLen}, rTip*1.45, rTip*1.18, segs, true, true)
}

func mtnkNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mtnkRNG struct {
	state uint64
}

func mtnkNewRNG(seed int64) *mtnkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtnkRNG{state: s}
}

func (r *mtnkRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtnkRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mtnkCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtnkCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtnkCleanZero(v[0]), mtnkCleanZero(v[1]), mtnkCleanZero(v[2])}
}

func mtnkIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtnkParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mtnkSRGBToLinear(float64(r) / 255.0),
		mtnkSRGBToLinear(float64(g) / 255.0),
		mtnkSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mtnkSRGBToLinear(c float64) float64 {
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

func mtnkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtank-*.tmp")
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
