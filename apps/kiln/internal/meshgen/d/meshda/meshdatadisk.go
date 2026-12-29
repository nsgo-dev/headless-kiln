package meshda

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mddkDefaultStyle  = "disk"
	mddkDefaultGlow   = "cyan"
	mddkDefaultDock   = true
	mddkDefaultWidth  = 0.0
	mddkDefaultDepth  = 0.0
	mddkDefaultHeight = 0.0
	mddkDefaultSeed   = int64(1)

	mddkMinDim = 0.02
	mddkMaxDim = 20.0
)

var MeshdatadiskCommand = &clikit.Command{
	Name:    "meshdatadisk",
	Summary: "Generate procedural sci-fi optical data disk, cyberpunk datapad, and encrypted holocron storage GLBs",
	Define:  mddkDefine,
}

type mddkOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Dock   bool
	Glow   string
	Seed   int64
}

type mddkReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Glow        string     `json:"glow"`
	Dock        bool       `json:"dock"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	HasEmissive bool       `json:"has_emissive"`
	BoundsMin   [3]float64 `json:"bounds_min"`
	BoundsMax   [3]float64 `json:"bounds_max"`
}

type mddkResult struct {
	clikit.Result
	mddkReport
}

func mddkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		dock    bool
		glow    string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mddkDefaultStyle, "data storage `style`: disk, datapad, or holocron")
	fs.Float64Var(&width, "width", mddkDefaultWidth, "target width in `meters` (0 uses style default)")
	fs.Float64Var(&depth, "depth", mddkDefaultDepth, "target depth in `meters` (0 uses style default)")
	fs.Float64Var(&height, "height", mddkDefaultHeight, "target height in `meters` (0 uses style default)")
	fs.BoolVar(&dock, "dock", mddkDefaultDock, "include reader dock, charging cradle, or pedestal dock")
	fs.StringVar(&glow, "glow", mddkDefaultGlow, "emissive data `color`: cyan, amber, violet, emerald, or crimson")
	fs.Int64Var(&seed, "seed", mddkDefaultSeed, "deterministic PRNG `seed` for circuit, LED, and sector variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh datadisk takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh datadisk needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "disk", "datapad", "holocron":
		default:
			return clikit.Usagef("-style must be disk, datapad, or holocron, got %q", style)
		}

		glow = strings.ToLower(strings.TrimSpace(glow))
		switch glow {
		case "cyan", "amber", "violet", "emerald", "crimson":
		default:
			return clikit.Usagef("-glow must be cyan, amber, violet, emerald, or crimson, got %q", glow)
		}

		if err := mddkValidateDim("width", width); err != nil {
			return err
		}
		if err := mddkValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mddkValidateDim("height", height); err != nil {
			return err
		}

		opts := mddkOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Dock:   dock,
			Glow:   glow,
			Seed:   seed,
		}

		rep, err := mddkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mddkResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdatadisk"},
			mddkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, glow=%s, dock=%t, size=%.3fx%.3fx%.3fm, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Glow, rep.Dock, rep.Width, rep.Depth, rep.Height,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mddkValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return clikit.Usagef("-%s must be finite and >= 0, got %v", name, v)
	}
	if v > 0 && (v < mddkMinDim || v > mddkMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%.2f, %.1f], got %v", name, mddkMinDim, mddkMaxDim, v)
	}
	return nil
}

// ============================================================================
// Material Slots & Palettes
// ============================================================================

const (
	mddkMatTitanium = iota
	mddkMatGunmetal
	mddkMatGold
	mddkMatScreen
	mddkMatCrystal
	mddkMatEmissive
	mddkMatAccent
	mddkMatCount
)

type mddkGlowPalette struct {
	primary [3]float32
	accent  [3]float32
	crystal [3]float32
}

func mddkGlowColors(glow string) mddkGlowPalette {
	switch glow {
	case "amber":
		return mddkGlowPalette{
			primary: [3]float32{1.00, 0.62, 0.10},
			accent:  [3]float32{0.20, 0.88, 1.00},
			crystal: [3]float32{0.96, 0.72, 0.30},
		}
	case "violet":
		return mddkGlowPalette{
			primary: [3]float32{0.68, 0.24, 1.00},
			accent:  [3]float32{0.16, 0.94, 0.92},
			crystal: [3]float32{0.70, 0.42, 0.98},
		}
	case "emerald":
		return mddkGlowPalette{
			primary: [3]float32{0.10, 0.94, 0.48},
			accent:  [3]float32{0.98, 0.78, 0.18},
			crystal: [3]float32{0.28, 0.92, 0.64},
		}
	case "crimson":
		return mddkGlowPalette{
			primary: [3]float32{1.00, 0.16, 0.22},
			accent:  [3]float32{1.00, 0.76, 0.22},
			crystal: [3]float32{0.96, 0.34, 0.38},
		}
	default: // cyan
		return mddkGlowPalette{
			primary: [3]float32{0.10, 0.88, 1.00},
			accent:  [3]float32{1.00, 0.64, 0.14},
			crystal: [3]float32{0.30, 0.88, 0.98},
		}
	}
}

func mddkBuildMaterials(glow, style string) [mddkMatCount]scenemodel.Material {
	gp := mddkGlowColors(glow)

	titanium := [3]float32{0.62, 0.66, 0.72}
	gunmetal := [3]float32{0.13, 0.15, 0.18}
	gold := [3]float32{0.86, 0.66, 0.26}
	if style == "holocron" {
		titanium = [3]float32{0.46, 0.49, 0.56}
		gunmetal = [3]float32{0.11, 0.12, 0.16}
		gold = [3]float32{0.90, 0.71, 0.28}
	}

	return [mddkMatCount]scenemodel.Material{
		mddkMatTitanium: {
			Name:      "brushed_titanium",
			BaseColor: math3d.Vec4{X: titanium[0], Y: titanium[1], Z: titanium[2], W: 1},
			Metallic:  0.86,
			Roughness: 0.28,
		},
		mddkMatGunmetal: {
			Name:      "matte_gunmetal",
			BaseColor: math3d.Vec4{X: gunmetal[0], Y: gunmetal[1], Z: gunmetal[2], W: 1},
			Metallic:  0.40,
			Roughness: 0.56,
		},
		mddkMatGold: {
			Name:      "gold_contacts",
			BaseColor: math3d.Vec4{X: gold[0], Y: gold[1], Z: gold[2], W: 1},
			Metallic:  0.94,
			Roughness: 0.20,
		},
		mddkMatScreen: {
			Name:      "optical_glass",
			BaseColor: math3d.Vec4{X: 0.04, Y: 0.06, Z: 0.09, W: 1},
			Metallic:  0.14,
			Roughness: 0.08,
		},
		mddkMatCrystal: {
			Name:        "translucent_crystal",
			BaseColor:   math3d.Vec4{X: gp.crystal[0], Y: gp.crystal[1], Z: gp.crystal[2], W: 0.44},
			Emissive:    math3d.Vec3{X: gp.crystal[0] * 0.25, Y: gp.crystal[1] * 0.25, Z: gp.crystal[2] * 0.25},
			Metallic:    0.08,
			Roughness:   0.06,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		},
		mddkMatEmissive: {
			Name:      "data_glow_" + glow,
			BaseColor: math3d.Vec4{X: gp.primary[0], Y: gp.primary[1], Z: gp.primary[2], W: 1},
			Emissive:  math3d.Vec3{X: gp.primary[0] * 2.4, Y: gp.primary[1] * 2.4, Z: gp.primary[2] * 2.4},
			Metallic:  0.05,
			Roughness: 0.18,
		},
		mddkMatAccent: {
			Name:      "status_led",
			BaseColor: math3d.Vec4{X: gp.accent[0], Y: gp.accent[1], Z: gp.accent[2], W: 1},
			Emissive:  math3d.Vec3{X: gp.accent[0] * 2.0, Y: gp.accent[1] * 2.0, Z: gp.accent[2] * 2.0},
			Metallic:  0.05,
			Roughness: 0.20,
		},
	}
}

// ============================================================================
// Build & Export Pipeline
// ============================================================================

func mddkBuild(opts mddkOptions) (*scenemodel.Built, mddkReport, error) {
	var subs [mddkMatCount]mddkSubmesh
	rng := mddkNewRNG(opts.Seed)

	switch opts.Style {
	case "disk":
		mddkBuildDisk(&subs, opts, rng)
	case "datapad":
		mddkBuildDatapad(&subs, opts, rng)
	case "holocron":
		mddkBuildHolocron(&subs, opts, rng)
	default:
		return nil, mddkReport{}, fmt.Errorf("gen mesh datadisk: unsupported style %q", opts.Style)
	}

	// Measure natural bounds.
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := range subs {
		for _, p := range subs[i].pos {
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
	if math.IsInf(bMin[1], 1) {
		return nil, mddkReport{}, errors.New("gen mesh datadisk: generated empty geometry")
	}

	natW := math.Max(bMax[0]-bMin[0], 1e-6)
	natH := math.Max(bMax[1]-bMin[1], 1e-6)
	natD := math.Max(bMax[2]-bMin[2], 1e-6)

	sx, sy, sz := mddkResolveScales(natW, natH, natD, opts.Width, opts.Height, opts.Depth)
	cx := (bMin[0] + bMax[0]) * 0.5
	cz := (bMin[2] + bMax[2]) * 0.5
	yOff := bMin[1]

	// Center X/Z, ground cleanly on y=0, and apply target scale.
	for i := range subs {
		for j := range subs[i].pos {
			p := subs[i].pos[j]
			subs[i].pos[j] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - yOff) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			// Re-normalize normals under non-uniform scale using inverse-transpose.
			if math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6 {
				n := subs[i].norm[j]
				nx := float64(n.X) / sx
				ny := float64(n.Y) / sy
				nz := float64(n.Z) / sz
				nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if nl > 1e-12 {
					subs[i].norm[j] = math3d.Vec3{
						X: float32(nx / nl),
						Y: float32(ny / nl),
						Z: float32(nz / nl),
					}
				}
			}
		}
	}

	mats := mddkBuildMaterials(opts.Glow, opts.Style)
	var parts []scenemodel.Part
	var matNames []string
	totalVerts := 0
	totalTris := 0
	hasEmissive := false
	outMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	outMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i := range subs {
		if len(subs[i].idx) == 0 {
			continue
		}
		m := subs[i].toMesh()
		slot := uint32(len(parts))
		mat := mats[i]
		if mat.Emissive.X > 0 || mat.Emissive.Y > 0 || mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       m,
			MeshID:     slot,
			MaterialID: slot,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
		for _, v := range m.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < outMin[0] {
				outMin[0] = x
			}
			if y < outMin[1] {
				outMin[1] = y
			}
			if z < outMin[2] {
				outMin[2] = z
			}
			if x > outMax[0] {
				outMax[0] = x
			}
			if y > outMax[1] {
				outMax[1] = y
			}
			if z > outMax[2] {
				outMax[2] = z
			}
		}
	}

	root := scene3d.NewNode("main")
	nodeName := "datadisk_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mddkReport{}, fmt.Errorf("gen mesh datadisk: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	cleanMin := mddkCleanVec3(outMin)
	cleanMax := mddkCleanVec3(outMax)
	rep := mddkReport{
		Style:       opts.Style,
		Glow:        opts.Glow,
		Dock:        opts.Dock,
		Width:       mddkRound4(cleanMax[0] - cleanMin[0]),
		Depth:       mddkRound4(cleanMax[2] - cleanMin[2]),
		Height:      mddkRound4(cleanMax[1] - cleanMin[1]),
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		HasEmissive: hasEmissive,
		BoundsMin:   cleanMin,
		BoundsMax:   cleanMax,
	}
	return built, rep, nil
}

func mddkResolveScales(natW, natH, natD, wantW, wantH, wantD float64) (float64, float64, float64) {
	sx, sy, sz := 1.0, 1.0, 1.0
	prod := 1.0
	cnt := 0
	if wantW > 0 {
		sx = wantW / natW
		prod *= sx
		cnt++
	}
	if wantH > 0 {
		sy = wantH / natH
		prod *= sy
		cnt++
	}
	if wantD > 0 {
		sz = wantD / natD
		prod *= sz
		cnt++
	}
	if cnt == 0 || cnt == 3 {
		return sx, sy, sz
	}
	fallback := math.Pow(prod, 1.0/float64(cnt))
	if wantW <= 0 {
		sx = fallback
	}
	if wantH <= 0 {
		sy = fallback
	}
	if wantD <= 0 {
		sz = fallback
	}
	return sx, sy, sz
}

func mddkWriteGLB(outPath string, opts mddkOptions) (mddkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mddkReport{}, errors.New("gen mesh datadisk: output path is required")
	}

	built, rep, err := mddkBuild(opts)
	if err != nil {
		return mddkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mddkReport{}, fmt.Errorf("gen mesh datadisk: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mddkReport{}, fmt.Errorf("gen mesh datadisk: mkdir: %w", err)
	}
	if err := mddkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mddkReport{}, fmt.Errorf("gen mesh datadisk: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mddkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdatadisk-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// ============================================================================
// Deterministic RNG & Math Helpers
// ============================================================================

type mddkRNG struct {
	state uint64
}

func mddkNewRNG(seed int64) *mddkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mddkRNG{state: s}
}

func (r *mddkRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mddkRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mddkRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float01()*(hi-lo)
}

func (r *mddkRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

type mddkVec3 struct {
	x, y, z float64
}

func (v mddkVec3) add(o mddkVec3) mddkVec3 { return mddkVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mddkVec3) sub(o mddkVec3) mddkVec3 { return mddkVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mddkVec3) scale(s float64) mddkVec3 {
	return mddkVec3{v.x * s, v.y * s, v.z * s}
}
func (v mddkVec3) cross(o mddkVec3) mddkVec3 {
	return mddkVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mddkVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mddkVec3) norm() mddkVec3 {
	l := v.len()
	if l < 1e-12 {
		return mddkVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mddkRotX(v mddkVec3, ang float64) mddkVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mddkVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mddkRotY(v mddkVec3, ang float64) mddkVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mddkVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mddkRotZ(v mddkVec3, ang float64) mddkVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mddkVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

// mddkXform applies Euler XYZ rotation followed by translation.
type mddkXform struct {
	rx, ry, rz float64
	offset     mddkVec3
}

func (xf mddkXform) point(v mddkVec3) mddkVec3 {
	p := v
	if xf.rx != 0 {
		p = mddkRotX(p, xf.rx)
	}
	if xf.ry != 0 {
		p = mddkRotY(p, xf.ry)
	}
	if xf.rz != 0 {
		p = mddkRotZ(p, xf.rz)
	}
	return p.add(xf.offset)
}

func (xf mddkXform) dir(v mddkVec3) mddkVec3 {
	p := v
	if xf.rx != 0 {
		p = mddkRotX(p, xf.rx)
	}
	if xf.ry != 0 {
		p = mddkRotY(p, xf.ry)
	}
	if xf.rz != 0 {
		p = mddkRotZ(p, xf.rz)
	}
	return p.norm()
}

func mddkRound4(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

func mddkCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mddkRound4(v[0]), mddkRound4(v[1]), mddkRound4(v[2])}
}

// ============================================================================
// Submesh & Procedural Primitives
// ============================================================================

type mddkSubmesh struct {
	pos  []math3d.Vec3
	norm []math3d.Vec3
	uv   []math3d.Vec2
	idx  []uint32
}

func (s *mddkSubmesh) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: s.pos,
		Normals:   s.norm,
		UVs:       s.uv,
		Indices:   s.idx,
	})
}

func (s *mddkSubmesh) addVert(p, n mddkVec3, u, v float64) uint32 {
	nn := n.norm()
	id := uint32(len(s.pos))
	s.pos = append(s.pos, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.norm = append(s.norm, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uv = append(s.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (s *mddkSubmesh) addFlatTri(a, b, c mddkVec3, ua, va, ub, vb, uc, vc float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() < 1e-12 {
		return
	}
	nn := n.norm()
	ia := s.addVert(a, nn, ua, va)
	ib := s.addVert(b, nn, ub, vb)
	ic := s.addVert(c, nn, uc, vc)
	s.idx = append(s.idx, ia, ib, ic)
}

func (s *mddkSubmesh) addQuad(a, b, c, d mddkVec3, u0, v0, u1, v1 float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() < 1e-12 {
		n = c.sub(a).cross(d.sub(a))
	}
	if n.len() < 1e-12 {
		return
	}
	nn := n.norm()
	ia := s.addVert(a, nn, u0, v0)
	ib := s.addVert(b, nn, u1, v0)
	ic := s.addVert(c, nn, u1, v1)
	id := s.addVert(d, nn, u0, v1)
	s.idx = append(s.idx, ia, ib, ic, ia, ic, id)
}

func (s *mddkSubmesh) addBoxX(center, size mddkVec3, xf mddkXform) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	corners := [8]mddkVec3{
		xf.point(mddkVec3{center.x - hx, center.y - hy, center.z - hz}), // 0: ---
		xf.point(mddkVec3{center.x + hx, center.y - hy, center.z - hz}), // 1: +--
		xf.point(mddkVec3{center.x + hx, center.y + hy, center.z - hz}), // 2: ++-
		xf.point(mddkVec3{center.x - hx, center.y + hy, center.z - hz}), // 3: -+-
		xf.point(mddkVec3{center.x - hx, center.y - hy, center.z + hz}), // 4: --+
		xf.point(mddkVec3{center.x + hx, center.y - hy, center.z + hz}), // 5: +-+
		xf.point(mddkVec3{center.x + hx, center.y + hy, center.z + hz}), // 6: +++
		xf.point(mddkVec3{center.x - hx, center.y + hy, center.z + hz}), // 7: -++
	}
	// Front (+Z), Back (-Z), Right (+X), Left (-X), Top (+Y), Bottom (-Y)
	s.addQuad(corners[4], corners[5], corners[6], corners[7], 0, 0, 1, 1)
	s.addQuad(corners[1], corners[0], corners[3], corners[2], 0, 0, 1, 1)
	s.addQuad(corners[5], corners[1], corners[2], corners[6], 0, 0, 1, 1)
	s.addQuad(corners[0], corners[4], corners[7], corners[3], 0, 0, 1, 1)
	s.addQuad(corners[7], corners[6], corners[2], corners[3], 0, 0, 1, 1)
	s.addQuad(corners[0], corners[1], corners[5], corners[4], 0, 0, 1, 1)
}

func (s *mddkSubmesh) addBox(center, size mddkVec3) {
	s.addBoxX(center, size, mddkXform{})
}

// addChamferBox builds an 8-sided chamfered rectangular prism extruded along Y,
// giving crisp beveled sci-fi edges on the XZ perimeter.
func (s *mddkSubmesh) addChamferBoxX(center, size mddkVec3, chamfer float64, xf mddkXform) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	c := math.Min(chamfer, math.Min(hx, hz)*0.45)
	if c <= 1e-6 {
		s.addBoxX(center, size, xf)
		return
	}
	ring := [8][2]float64{
		{-hx + c, -hz},
		{hx - c, -hz},
		{hx, -hz + c},
		{hx, hz - c},
		{hx - c, hz},
		{-hx + c, hz},
		{-hx, hz - c},
		{-hx, -hz + c},
	}
	var bot, top [8]mddkVec3
	for i, pt := range ring {
		bot[i] = xf.point(mddkVec3{center.x + pt[0], center.y - hy, center.z + pt[1]})
		top[i] = xf.point(mddkVec3{center.x + pt[0], center.y + hy, center.z + pt[1]})
	}
	// Side walls (CCW outward).
	for i := 0; i < 8; i++ {
		ni := (i + 1) % 8
		u0 := float64(i) / 8.0
		u1 := float64(i+1) / 8.0
		s.addQuad(bot[ni], bot[i], top[i], top[ni], u0, 0, u1, 1)
	}
	// Top cap (+Y) & bottom cap (-Y) fans from center.
	topC := xf.point(mddkVec3{center.x, center.y + hy, center.z})
	botC := xf.point(mddkVec3{center.x, center.y - hy, center.z})
	for i := 0; i < 8; i++ {
		ni := (i + 1) % 8
		u0 := (ring[i][0] + hx) / math.Max(size.x, 1e-6)
		v0 := (ring[i][1] + hz) / math.Max(size.z, 1e-6)
		u1 := (ring[ni][0] + hx) / math.Max(size.x, 1e-6)
		v1 := (ring[ni][1] + hz) / math.Max(size.z, 1e-6)
		s.addFlatTri(topC, top[ni], top[i], 0.5, 0.5, u1, v1, u0, v0)
		s.addFlatTri(botC, bot[i], bot[ni], 0.5, 0.5, u0, v0, u1, v1)
	}
}

// addCylinderY builds a smooth-sided cylinder/frustum aligned along local Y, transformed by xf.
func (s *mddkSubmesh) addCylinderYX(center mddkVec3, rBot, rTop, height float64, segs int, capBot, capTop bool, xf mddkXform) {
	if segs < 3 {
		segs = 3
	}
	hy := height * 0.5
	slope := (rBot - rTop) / math.Max(height, 1e-6)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pB0 := xf.point(mddkVec3{center.x + c0*rBot, center.y - hy, center.z + s0*rBot})
		pB1 := xf.point(mddkVec3{center.x + c1*rBot, center.y - hy, center.z + s1*rBot})
		pT0 := xf.point(mddkVec3{center.x + c0*rTop, center.y + hy, center.z + s0*rTop})
		pT1 := xf.point(mddkVec3{center.x + c1*rTop, center.y + hy, center.z + s1*rTop})

		n0 := xf.dir(mddkVec3{c0, slope, s0})
		n1 := xf.dir(mddkVec3{c1, slope, s1})
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		iB0 := s.addVert(pB0, n0, u0, 0)
		iB1 := s.addVert(pB1, n1, u1, 0)
		iT1 := s.addVert(pT1, n1, u1, 1)
		iT0 := s.addVert(pT0, n0, u0, 1)
		// CCW outward when viewed from outside (+radial): (pB1, pB0, pT0, pT1)
		s.idx = append(s.idx, iB1, iB0, iT0, iB1, iT0, iT1)
	}
	if capTop && rTop > 1e-6 {
		topC := xf.point(mddkVec3{center.x, center.y + hy, center.z})
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := xf.point(mddkVec3{center.x + math.Cos(a0)*rTop, center.y + hy, center.z + math.Sin(a0)*rTop})
			p1 := xf.point(mddkVec3{center.x + math.Cos(a1)*rTop, center.y + hy, center.z + math.Sin(a1)*rTop})
			s.addFlatTri(topC, p1, p0, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		}
	}
	if capBot && rBot > 1e-6 {
		botC := xf.point(mddkVec3{center.x, center.y - hy, center.z})
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := xf.point(mddkVec3{center.x + math.Cos(a0)*rBot, center.y - hy, center.z + math.Sin(a0)*rBot})
			p1 := xf.point(mddkVec3{center.x + math.Cos(a1)*rBot, center.y - hy, center.z + math.Sin(a1)*rBot})
			s.addFlatTri(botC, p0, p1, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		}
	}
}

// addArcRingYX builds a hollow annular ring (or partial arc from angStart to angEnd)
// in the local XZ plane extruded along local Y.
func (s *mddkSubmesh) addArcRingYX(center mddkVec3, rIn, rOut, height, angStart, angEnd float64, segs int, xf mddkXform) {
	if segs < 1 || rOut <= rIn || height <= 0 {
		return
	}
	hy := height * 0.5
	fullCircle := math.Abs((angEnd-angStart)-2.0*math.Pi) < 1e-4

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := angStart + t0*(angEnd-angStart)
		a1 := angStart + t1*(angEnd-angStart)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		ob0 := xf.point(mddkVec3{center.x + c0*rOut, center.y - hy, center.z + s0*rOut})
		ob1 := xf.point(mddkVec3{center.x + c1*rOut, center.y - hy, center.z + s1*rOut})
		ot0 := xf.point(mddkVec3{center.x + c0*rOut, center.y + hy, center.z + s0*rOut})
		ot1 := xf.point(mddkVec3{center.x + c1*rOut, center.y + hy, center.z + s1*rOut})

		ib0 := xf.point(mddkVec3{center.x + c0*rIn, center.y - hy, center.z + s0*rIn})
		ib1 := xf.point(mddkVec3{center.x + c1*rIn, center.y - hy, center.z + s1*rIn})
		it0 := xf.point(mddkVec3{center.x + c0*rIn, center.y + hy, center.z + s0*rIn})
		it1 := xf.point(mddkVec3{center.x + c1*rIn, center.y + hy, center.z + s1*rIn})

		// Outer wall.
		s.addQuad(ob1, ob0, ot0, ot1, t0, 0, t1, 1)
		// Inner wall.
		s.addQuad(ib0, ib1, it1, it0, t0, 0, t1, 1)
		// Top annular face (+Y).
		s.addQuad(it0, it1, ot1, ot0, t0, 0, t1, 1)
		// Bottom annular face (-Y).
		s.addQuad(ob0, ob1, ib1, ib0, t0, 0, t1, 1)
	}

	if !fullCircle {
		c0, s0 := math.Cos(angStart), math.Sin(angStart)
		c1, s1 := math.Cos(angEnd), math.Sin(angEnd)
		// Start cap.
		s.addQuad(
			xf.point(mddkVec3{center.x + c0*rOut, center.y - hy, center.z + s0*rOut}),
			xf.point(mddkVec3{center.x + c0*rIn, center.y - hy, center.z + s0*rIn}),
			xf.point(mddkVec3{center.x + c0*rIn, center.y + hy, center.z + s0*rIn}),
			xf.point(mddkVec3{center.x + c0*rOut, center.y + hy, center.z + s0*rOut}),
			0, 0, 1, 1,
		)
		// End cap.
		s.addQuad(
			xf.point(mddkVec3{center.x + c1*rIn, center.y - hy, center.z + s1*rIn}),
			xf.point(mddkVec3{center.x + c1*rOut, center.y - hy, center.z + s1*rOut}),
			xf.point(mddkVec3{center.x + c1*rOut, center.y + hy, center.z + s1*rOut}),
			xf.point(mddkVec3{center.x + c1*rIn, center.y + hy, center.z + s1*rIn}),
			0, 0, 1, 1,
		)
	}
}

func (s *mddkSubmesh) addRingYX(center mddkVec3, rIn, rOut, height float64, segs int, xf mddkXform) {
	s.addArcRingYX(center, rIn, rOut, height, 0, 2.0*math.Pi, segs, xf)
}

// addTorusYX builds a smooth torus in the local XZ plane transformed by xf.
func (s *mddkSubmesh) addTorusYX(center mddkVec3, majorR, minorR float64, majSegs, minSegs int, xf mddkXform) {
	if majSegs < 6 {
		majSegs = 6
	}
	if minSegs < 4 {
		minSegs = 4
	}
	for i := 0; i < majSegs; i++ {
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		a0 := u0 * 2.0 * math.Pi
		a1 := u1 * 2.0 * math.Pi
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)

		for j := 0; j < minSegs; j++ {
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)
			b0 := v0 * 2.0 * math.Pi
			b1 := v1 * 2.0 * math.Pi
			cb0, sb0 := math.Cos(b0), math.Sin(b0)
			cb1, sb1 := math.Cos(b1), math.Sin(b1)

			pt := func(ca, sa, cb, sb float64) (mddkVec3, mddkVec3) {
				r := majorR + minorR*cb
				p := xf.point(mddkVec3{center.x + ca*r, center.y + minorR*sb, center.z + sa*r})
				n := xf.dir(mddkVec3{ca * cb, sb, sa * cb})
				return p, n
			}

			p00, n00 := pt(ca0, sa0, cb0, sb0)
			p10, n10 := pt(ca1, sa1, cb0, sb0)
			p11, n11 := pt(ca1, sa1, cb1, sb1)
			p01, n01 := pt(ca0, sa0, cb1, sb1)

			i00 := s.addVert(p00, n00, u0, v0)
			i10 := s.addVert(p10, n10, u1, v0)
			i11 := s.addVert(p11, n11, u1, v1)
			i01 := s.addVert(p01, n01, u0, v1)
			s.idx = append(s.idx, i00, i01, i11, i00, i11, i10)
		}
	}
}

// addOctahedronX builds a faceted 8-triangle octahedron (bi-pyramid) centered at center.
func (s *mddkSubmesh) addOctahedronX(center mddkVec3, rx, ry, rz float64, xf mddkXform) {
	top := xf.point(mddkVec3{center.x, center.y + ry, center.z})
	bot := xf.point(mddkVec3{center.x, center.y - ry, center.z})
	eq := [4]mddkVec3{
		xf.point(mddkVec3{center.x + rx, center.y, center.z}),
		xf.point(mddkVec3{center.x, center.y, center.z + rz}),
		xf.point(mddkVec3{center.x - rx, center.y, center.z}),
		xf.point(mddkVec3{center.x, center.y, center.z - rz}),
	}
	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		s.addFlatTri(top, eq[ni], eq[i], 0.5, 1, 1, 0.5, 0, 0.5)
		s.addFlatTri(bot, eq[i], eq[ni], 0.5, 0, 0, 0.5, 1, 0.5)
	}
}

// ============================================================================
// Style 1: Sci-Fi Optical Data Disk & Reader Dock ("disk")
// ============================================================================

func mddkBuildDisk(subs *[mddkMatCount]mddkSubmesh, opts mddkOptions, rng *mddkRNG) {
	ti := &subs[mddkMatTitanium]
	gm := &subs[mddkMatGunmetal]
	gd := &subs[mddkMatGold]
	sc := &subs[mddkMatScreen]
	cr := &subs[mddkMatCrystal]
	em := &subs[mddkMatEmissive]
	ac := &subs[mddkMatAccent]

	// Determine disk placement transform: tilted in the reader dock or flat on table.
	diskXF := mddkXform{offset: mddkVec3{0, 0.014, 0}}
	if opts.Dock {
		// Seated upright at a sleek 62-degree presentation angle inside the dock slot.
		diskXF = mddkXform{
			rx:     -math.Pi * 0.34,
			offset: mddkVec3{0, 0.096, -0.012},
		}
	}

	// --- Optical Data Disk Cartridge (local XZ disk, thickness along local Y) ---
	const segs = 36
	diskR := 0.090
	diskT := 0.015

	// Outer armored titanium perimeter ring split into 6 segments with recessed radial grip notches.
	notchCount := 6
	notchGap := 0.11 // radians per grip notch
	span := (2.0*math.Pi)/float64(notchCount) - notchGap
	for i := 0; i < notchCount; i++ {
		a0 := float64(i)*(2.0*math.Pi)/float64(notchCount) + notchGap*0.5
		ti.addArcRingYX(mddkVec3{}, 0.075, diskR, diskT, a0, a0+span, 6, diskXF)
		// Subtle chamfered rim lip on top and bottom of each armor arc.
		ti.addArcRingYX(mddkVec3{0, diskT*0.5 + 0.0014, 0}, 0.078, diskR-0.003, 0.0028, a0+0.03, a0+span-0.03, 5, diskXF)
		ti.addArcRingYX(mddkVec3{0, -diskT*0.5 - 0.0014, 0}, 0.078, diskR-0.003, 0.0028, a0+0.03, a0+span-0.03, 5, diskXF)
		// Recessed gunmetal grip notch saddle between armor arcs.
		gm.addArcRingYX(mddkVec3{}, 0.073, diskR-0.006, diskT*0.78, a0-notchGap*0.5, a0, 2, diskXF)
	}

	// Inner recessed dark optical substrate platter.
	sc.addRingYX(mddkVec3{}, 0.028, 0.075, diskT*0.66, segs, diskXF)

	// Concentric metallic & gold optical data track rings on both faces.
	trackRadii := [][2]float64{
		{0.064, 0.070},
		{0.052, 0.057},
		{0.041, 0.045},
	}
	for idx, tr := range trackRadii {
		target := ti
		if idx%2 == 1 {
			target = gd
		}
		target.addRingYX(mddkVec3{0, diskT*0.33 + 0.0012, 0}, tr[0], tr[1], 0.0024, segs, diskXF)
		target.addRingYX(mddkVec3{0, -diskT*0.33 - 0.0012, 0}, tr[0], tr[1], 0.0024, segs, diskXF)
	}

	// Glowing primary emissive data ring + seeded segmented optical sector arcs.
	em.addRingYX(mddkVec3{0, diskT*0.33 + 0.0015, 0}, 0.058, 0.0625, 0.0022, segs, diskXF)
	em.addRingYX(mddkVec3{0, -diskT*0.33 - 0.0015, 0}, 0.058, 0.0625, 0.0022, segs, diskXF)

	sectorCount := 5 + rng.intN(4)
	basePhase := rng.rangeF(0, 2.0*math.Pi)
	for i := 0; i < sectorCount; i++ {
		a0 := basePhase + float64(i)*(2.0*math.Pi/float64(sectorCount)) + 0.06
		a1 := a0 + rng.rangeF(0.22, 0.44)
		em.addArcRingYX(mddkVec3{0, diskT*0.33 + 0.0016, 0}, 0.0465, 0.0505, 0.0020, a0, a1, 5, diskXF)
		em.addArcRingYX(mddkVec3{0, -diskT*0.33 - 0.0016, 0}, 0.0465, 0.0505, 0.0020, a0, a1, 5, diskXF)
	}

	// Translucent crystalline core disc & magnetic spindle hub clamps.
	cr.addCylinderYX(mddkVec3{}, 0.030, 0.030, diskT*0.72, 24, true, true, diskXF)
	em.addRingYX(mddkVec3{}, 0.011, 0.016, diskT*0.86, 20, diskXF)
	ti.addRingYX(mddkVec3{0, diskT * 0.38, 0}, 0.016, 0.025, 0.004, 24, diskXF)
	ti.addRingYX(mddkVec3{0, -diskT * 0.38, 0}, 0.016, 0.025, 0.004, 24, diskXF)
	gm.addCylinderYX(mddkVec3{}, 0.010, 0.010, diskT*0.92, 16, true, true, diskXF)

	// Bottom edge-connector docking tab with gold contact fingers.
	gm.addBoxX(mddkVec3{0, 0, diskR + 0.004}, mddkVec3{0.052, diskT * 0.72, 0.016}, diskXF)
	for i := -3; i <= 3; i++ {
		px := float64(i) * 0.0062
		gd.addBoxX(mddkVec3{px, diskT * 0.37, diskR + 0.006}, mddkVec3{0.0034, 0.0018, 0.011}, diskXF)
		gd.addBoxX(mddkVec3{px, -diskT * 0.37, diskR + 0.006}, mddkVec3{0.0034, 0.0018, 0.011}, diskXF)
	}

	// Write-protect status LED pip on the upper perimeter bezel.
	ac.addBoxX(mddkVec3{0, diskT*0.5 + 0.002, -diskR + 0.009}, mddkVec3{0.014, 0.0032, 0.005}, diskXF)

	// --- Optional Compact Optical Reader Dock ---
	if !opts.Dock {
		// Add 4 minimal protective rubber/gunmetal feet under the flat disk.
		for i := 0; i < 4; i++ {
			a := float64(i)*math.Pi*0.5 + math.Pi*0.25
			gm.addCylinderYX(mddkVec3{math.Cos(a) * 0.068, 0.003, math.Sin(a) * 0.068}, 0.007, 0.007, 0.006, 10, true, true, mddkXform{})
		}
		return
	}

	// Main chamfered matte-gunmetal dock chassis.
	gm.addChamferBoxX(mddkVec3{0, 0.020, 0.006}, mddkVec3{0.236, 0.032, 0.188}, 0.022, mddkXform{})
	// Anti-slip feet under corners.
	for _, sx := range []float64{-0.092, 0.092} {
		for _, sz := range []float64{-0.066, 0.078} {
			gm.addCylinderYX(mddkVec3{sx, 0.0025, sz}, 0.012, 0.014, 0.005, 12, true, true, mddkXform{})
		}
	}

	// Upper brushed titanium deck & angled disk-reader saddle cheeks.
	ti.addChamferBoxX(mddkVec3{0, 0.039, 0.004}, mddkVec3{0.214, 0.008, 0.164}, 0.018, mddkXform{})
	// Left & right sculpted cradle cheeks framing the inserted disk.
	for _, side := range []float64{-1, 1} {
		gm.addChamferBoxX(mddkVec3{side * 0.088, 0.056, -0.008}, mddkVec3{0.028, 0.030, 0.112}, 0.006, mddkXform{})
		ti.addBox(mddkVec3{side * 0.088, 0.072, -0.008}, mddkVec3{0.020, 0.004, 0.096})
		// Cooling vent louvers along the outer flanks.
		for k := -2; k <= 2; k++ {
			ti.addBox(mddkVec3{side * 0.117, 0.021, 0.004 + float64(k)*0.018}, mddkVec3{0.004, 0.012, 0.008})
		}
	}

	// Internal recessed slot rail & gold pogo-pin reader contacts.
	sc.addBox(mddkVec3{0, 0.044, 0.020}, mddkVec3{0.146, 0.005, 0.036})
	for i := -4; i <= 4; i++ {
		gd.addCylinderYX(mddkVec3{float64(i) * 0.011, 0.049, 0.026}, 0.0022, 0.0018, 0.009, 8, true, true, mddkXform{})
	}

	// Front sloped status console with glowing read-progress bar & status LEDs.
	frontXF := mddkXform{rx: 0.36, offset: mddkVec3{0, 0.026, 0.094}}
	sc.addBoxX(mddkVec3{0, 0, 0}, mddkVec3{0.140, 0.016, 0.006}, frontXF)
	em.addBoxX(mddkVec3{-0.016, 0, 0.0035}, mddkVec3{0.082, 0.0045, 0.002}, frontXF)
	for i := 0; i < 3; i++ {
		mat := ac
		if i == 0 {
			mat = em
		}
		mat.addBoxX(mddkVec3{0.038 + float64(i)*0.011, 0, 0.0035}, mddkVec3{0.006, 0.005, 0.0025}, frontXF)
	}

	// Rear armored data-link port housing & gold pins.
	gm.addBox(mddkVec3{0, 0.022, -0.092}, mddkVec3{0.064, 0.020, 0.014})
	ti.addBox(mddkVec3{0, 0.022, -0.099}, mddkVec3{0.044, 0.012, 0.004})
	for i := -2; i <= 2; i++ {
		gd.addBox(mddkVec3{float64(i) * 0.007, 0.022, -0.100}, mddkVec3{0.003, 0.005, 0.003})
	}
}

// ============================================================================
// Style 2: Rugged Cyberpunk Data-Pad & Charging Cradle ("datapad")
// ============================================================================

func mddkBuildDatapad(subs *[mddkMatCount]mddkSubmesh, opts mddkOptions, rng *mddkRNG) {
	ti := &subs[mddkMatTitanium]
	gm := &subs[mddkMatGunmetal]
	gd := &subs[mddkMatGold]
	sc := &subs[mddkMatScreen]
	cr := &subs[mddkMatCrystal]
	em := &subs[mddkMatEmissive]
	ac := &subs[mddkMatAccent]

	// Tablet local space: width along X (0.19), height along Y (0.25), thickness along Z (0.018).
	// Front screen faces +Z.
	padXF := mddkXform{
		rx:     -math.Pi * 0.44, // lying nearly flat with slight ergonomic tilt
		offset: mddkVec3{0, 0.024, 0},
	}
	if opts.Dock {
		padXF = mddkXform{
			rx:     -0.38, // tilted back ~22 deg in desktop charging cradle
			offset: mddkVec3{0, 0.148, -0.008},
		}
	}

	padW, padH, padT := 0.194, 0.254, 0.018

	// Main armored gunmetal body.
	gm.addBoxX(mddkVec3{0, 0, 0}, mddkVec3{padW, padH, padT}, padXF)

	// Reinforced brushed titanium corner bumpers (4 corners).
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			ti.addBoxX(mddkVec3{sx * (padW*0.5 - 0.010), sy * (padH*0.5 - 0.010), 0}, mddkVec3{0.032, 0.032, padT + 0.004}, padXF)
			gm.addBoxX(mddkVec3{sx * (padW*0.5 + 0.002), sy * (padH*0.5 - 0.012), 0}, mddkVec3{0.008, 0.026, padT + 0.002}, padXF)
		}
	}

	// Left & right ribbed tactical side grip rails.
	for _, side := range []float64{-1, 1} {
		gm.addBoxX(mddkVec3{side * (padW*0.5 + 0.004), 0, 0}, mddkVec3{0.008, padH * 0.62, padT * 0.84}, padXF)
		for k := -4; k <= 4; k++ {
			ti.addBoxX(mddkVec3{side * (padW*0.5 + 0.008), float64(k) * 0.014, 0}, mddkVec3{0.003, 0.006, padT * 0.72}, padXF)
		}
	}

	// Front beveled titanium screen bezel & dark optical glass display panel.
	scrW, scrH := 0.156, 0.172
	scrY := 0.018
	ti.addBoxX(mddkVec3{0, scrY, padT*0.5 + 0.0012}, mddkVec3{scrW + 0.012, scrH + 0.012, 0.003}, padXF)
	sc.addBoxX(mddkVec3{0, scrY, padT*0.5 + 0.0024}, mddkVec3{scrW, scrH, 0.002}, padXF)

	// Glowing tactical HUD elements layered cleanly above screen glass.
	hudZ := padT*0.5 + 0.0040
	// Header status bar & accent signal pips.
	em.addBoxX(mddkVec3{-0.018, scrY + scrH*0.5 - 0.014, hudZ}, mddkVec3{0.104, 0.008, 0.0012}, padXF)
	for i := 0; i < 3; i++ {
		ac.addBoxX(mddkVec3{0.044 + float64(i)*0.010, scrY + scrH*0.5 - 0.014, hudZ}, mddkVec3{0.006, 0.008, 0.0012}, padXF)
	}
	// Horizontal tactical divider line.
	em.addBoxX(mddkVec3{0, scrY + 0.012, hudZ}, mddkVec3{scrW - 0.018, 0.0025, 0.0010}, padXF)
	// Seeded telemetry bar-graph columns in upper half.
	const bars = 8
	for i := 0; i < bars; i++ {
		bh := rng.rangeF(0.014, 0.046)
		bx := -0.056 + float64(i)*0.016
		by := scrY + 0.018 + bh*0.5
		mat := em
		if i == bars-1 || i == 2 {
			mat = ac
		}
		mat.addBoxX(mddkVec3{bx, by, hudZ}, mddkVec3{0.009, bh, 0.0012}, padXF)
	}
	// Lower half: left wireframe-like target box & right data readout lines.
	em.addBoxX(mddkVec3{-0.042, scrY - 0.036, hudZ}, mddkVec3{0.048, 0.0026, 0.0012}, padXF)
	em.addBoxX(mddkVec3{-0.042, scrY - 0.068, hudZ}, mddkVec3{0.048, 0.0026, 0.0012}, padXF)
	em.addBoxX(mddkVec3{-0.065, scrY - 0.052, hudZ}, mddkVec3{0.0026, 0.034, 0.0012}, padXF)
	em.addBoxX(mddkVec3{-0.019, scrY - 0.052, hudZ}, mddkVec3{0.0026, 0.034, 0.0012}, padXF)
	ac.addBoxX(mddkVec3{-0.042, scrY - 0.052, hudZ}, mddkVec3{0.010, 0.010, 0.0012}, padXF)

	for r := 0; r < 4; r++ {
		lineW := rng.rangeF(0.038, 0.066)
		ly := scrY - 0.026 - float64(r)*0.014
		em.addBoxX(mddkVec3{0.006 + lineW*0.5, ly, hudZ}, mddkVec3{lineW, 0.0045, 0.0012}, padXF)
	}

	// Physical tactile macro buttons & thumb-pad below the display.
	btnY := -padH*0.5 + 0.032
	for i := 0; i < 4; i++ {
		bx := -0.054 + float64(i)*0.026
		gm.addBoxX(mddkVec3{bx, btnY, padT*0.5 + 0.0028}, mddkVec3{0.018, 0.014, 0.005}, padXF)
		gd.addBoxX(mddkVec3{bx, btnY + 0.004, padT*0.5 + 0.0056}, mddkVec3{0.010, 0.0025, 0.0012}, padXF)
	}
	// Right-side tactile circular thumb-wheel / directional pad.
	ti.addCylinderYX(mddkVec3{}, 0.016, 0.014, 0.005, 16, true, true, mddkXform{
		rx:     padXF.rx + math.Pi*0.5,
		offset: padXF.point(mddkVec3{0.056, btnY, padT*0.5 + 0.0026}),
	})
	ac.addBoxX(mddkVec3{0.056, btnY, padT*0.5 + 0.0058}, mddkVec3{0.006, 0.006, 0.0018}, padXF)

	// Top front optical scanner lens & speaker grille.
	ti.addBoxX(mddkVec3{-0.018, padH*0.5 - 0.010, padT*0.5 + 0.0015}, mddkVec3{0.044, 0.004, 0.002}, padXF)
	cr.addBoxX(mddkVec3{0.034, padH*0.5 - 0.010, padT*0.5 + 0.0022}, mddkVec3{0.012, 0.008, 0.003}, padXF)

	// Side stylus dock channel & seated metallic stylus with gold nib along right edge.
	stylusX := padW*0.5 + 0.014
	gm.addBoxX(mddkVec3{stylusX - 0.003, 0.010, -0.002}, mddkVec3{0.010, 0.132, 0.012}, padXF)
	ti.addCylinderYX(mddkVec3{stylusX, 0.014, 0.001}, 0.0042, 0.0042, 0.148, 12, true, true, padXF)
	gd.addCylinderYX(mddkVec3{stylusX, -0.068, 0.001}, 0.0012, 0.0042, 0.016, 12, true, true, padXF)
	em.addCylinderYX(mddkVec3{stylusX, 0.090, 0.001}, 0.0044, 0.0044, 0.006, 12, true, true, padXF)

	// Bottom gold data-port connector pins.
	gm.addBoxX(mddkVec3{0, -padH*0.5 - 0.002, 0}, mddkVec3{0.064, 0.006, padT * 0.62}, padXF)
	for i := -3; i <= 3; i++ {
		gd.addBoxX(mddkVec3{float64(i) * 0.007, -padH*0.5 - 0.005, 0}, mddkVec3{0.0035, 0.003, 0.006}, padXF)
	}

	// Rear heat-sink fins & optical sensor module.
	gm.addBoxX(mddkVec3{0, -0.010, -padT*0.5 - 0.004}, mddkVec3{0.126, 0.136, 0.008}, padXF)
	for k := -3; k <= 3; k++ {
		ti.addBoxX(mddkVec3{0, -0.010 + float64(k)*0.016, -padT*0.5 - 0.009}, mddkVec3{0.106, 0.005, 0.004}, padXF)
	}
	ti.addBoxX(mddkVec3{0.042, 0.088, -padT*0.5 - 0.003}, mddkVec3{0.032, 0.024, 0.006}, padXF)
	cr.addBoxX(mddkVec3{0.042, 0.088, -padT*0.5 - 0.0065}, mddkVec3{0.016, 0.014, 0.003}, padXF)

	// --- Optional Desktop Charging Cradle ---
	if !opts.Dock {
		return
	}

	// Weighted chamfered matte-gunmetal cradle base.
	gm.addChamferBoxX(mddkVec3{0, 0.018, 0.006}, mddkVec3{0.228, 0.032, 0.156}, 0.020, mddkXform{})
	// Brushed titanium side cheek-plates.
	for _, side := range []float64{-1, 1} {
		ti.addBox(mddkVec3{side * 0.114, 0.024, 0.006}, mddkVec3{0.008, 0.028, 0.128})
	}
	// Front retaining lip & glowing charge-status strip.
	gm.addBox(mddkVec3{0, 0.040, 0.062}, mddkVec3{0.172, 0.024, 0.018})
	em.addBox(mddkVec3{0, 0.034, 0.072}, mddkVec3{0.118, 0.0045, 0.003})
	ac.addBox(mddkVec3{0.072, 0.034, 0.072}, mddkVec3{0.008, 0.005, 0.003})

	// Angled rear support spine behind the datapad.
	spineXF := mddkXform{rx: -0.38, offset: mddkVec3{0, 0.086, -0.042}}
	gm.addBoxX(mddkVec3{0, 0, 0}, mddkVec3{0.132, 0.118, 0.022}, spineXF)
	for _, sx := range []float64{-0.046, 0, 0.046} {
		ti.addBoxX(mddkVec3{sx, 0, -0.012}, mddkVec3{0.012, 0.104, 0.006}, spineXF)
	}

	// Gold charging contact bar inside the cradle trough.
	for i := -3; i <= 3; i++ {
		gd.addBox(mddkVec3{float64(i) * 0.009, 0.036, 0.036}, mddkVec3{0.004, 0.006, 0.008})
	}
}

// ============================================================================
// Style 3: Encrypted Geometric Holocron Relic & Pedestal Dock ("holocron")
// ============================================================================

func mddkBuildHolocron(subs *[mddkMatCount]mddkSubmesh, opts mddkOptions, rng *mddkRNG) {
	ti := &subs[mddkMatTitanium]
	gm := &subs[mddkMatGunmetal]
	gd := &subs[mddkMatGold]
	sc := &subs[mddkMatScreen]
	cr := &subs[mddkMatCrystal]
	em := &subs[mddkMatEmissive]
	ac := &subs[mddkMatAccent]

	// Holocron cube center height: levitating above pedestal or resting on corner feet.
	cubeCenterY := 0.095
	if opts.Dock {
		cubeCenterY = 0.172
	}
	cubeYaw := math.Pi*0.25 + rng.rangeF(-0.08, 0.08)
	cubeXF := mddkXform{
		ry:     cubeYaw,
		offset: mddkVec3{0, cubeCenterY, 0},
	}

	half := 0.072 // 14.4 cm ornate cube
	edgeT := 0.012

	// 12 outer edge struts connecting the 8 corners of the holocron cube.
	for _, s1 := range []float64{-1, 1} {
		for _, s2 := range []float64{-1, 1} {
			// X-aligned edges
			ti.addBoxX(mddkVec3{0, s1 * half, s2 * half}, mddkVec3{half*2 + edgeT, edgeT, edgeT}, cubeXF)
			// Y-aligned edges
			ti.addBoxX(mddkVec3{s1 * half, 0, s2 * half}, mddkVec3{edgeT, half*2 + edgeT, edgeT}, cubeXF)
			// Z-aligned edges
			ti.addBoxX(mddkVec3{s1 * half, s2 * half, 0}, mddkVec3{edgeT, edgeT, half*2 + edgeT}, cubeXF)
		}
	}

	// 8 ornate tri-axis filigree corner brackets (titanium armor + gold corner inlays).
	armLen := 0.036
	armT := 0.017
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				cx, cy, cz := sx*half, sy*half, sz*half
				// Outer titanium corner cap.
				gm.addBoxX(mddkVec3{cx, cy, cz}, mddkVec3{armT, armT, armT}, cubeXF)
				// Gold filigree L-arms along X, Y, Z.
				gd.addBoxX(mddkVec3{cx - sx*armLen*0.35, cy, cz}, mddkVec3{armLen * 0.7, 0.008, 0.019}, cubeXF)
				gd.addBoxX(mddkVec3{cx, cy - sy*armLen*0.35, cz}, mddkVec3{0.019, armLen * 0.7, 0.008}, cubeXF)
				gd.addBoxX(mddkVec3{cx, cy, cz - sz*armLen*0.35}, mddkVec3{0.008, 0.019, armLen * 0.7}, cubeXF)
			}
		}
	}

	// 6 translucent crystal face panes & interlocking gold circuit/glyph rings on each face.
	paneSpan := half*2 - edgeT*1.4
	paneT := 0.005
	faceXFs := []mddkXform{
		cubeXF, // +Y top
		{rx: math.Pi, ry: cubeYaw, offset: cubeXF.offset},                      // -Y bottom
		{rx: math.Pi * 0.5, ry: cubeYaw, offset: cubeXF.offset},                // +Z front
		{rx: -math.Pi * 0.5, ry: cubeYaw, offset: cubeXF.offset},               // -Z back
		{rx: math.Pi * 0.5, ry: cubeYaw + math.Pi*0.5, offset: cubeXF.offset},  // +X right
		{rx: -math.Pi * 0.5, ry: cubeYaw + math.Pi*0.5, offset: cubeXF.offset}, // -X left
	}
	for fi, fxf := range faceXFs {
		// Recessed translucent crystal window pane.
		cr.addBoxX(mddkVec3{0, half - 0.004, 0}, mddkVec3{paneSpan, paneT, paneSpan}, fxf)
		// Central circular gold encryption ring on each face.
		gd.addRingYX(mddkVec3{0, half + 0.001, 0}, 0.024, 0.031, 0.004, 24, fxf)
		// 4 orthogonal gold circuit bridges connecting the encryption ring to the edge frame.
		for _, sgn := range []float64{-1, 1} {
			gd.addBoxX(mddkVec3{sgn * 0.047, half + 0.001, 0}, mddkVec3{0.034, 0.0035, 0.006}, fxf)
			gd.addBoxX(mddkVec3{0, half + 0.001, sgn * 0.047}, mddkVec3{0.006, 0.0035, 0.034}, fxf)
		}
		// Glowing accent encryption node at each face center (seeded alternating intensity).
		nodeMat := em
		if (fi+rng.intN(2))%2 == 1 {
			nodeMat = ac
		}
		nodeMat.addRingYX(mddkVec3{0, half + 0.0025, 0}, 0.012, 0.017, 0.003, 16, fxf)
	}

	// Inner floating glowing octahedron energy core + twin intersecting gimbal rings.
	em.addOctahedronX(mddkVec3{}, 0.030, 0.038, 0.030, cubeXF)
	gd.addTorusYX(mddkVec3{}, 0.046, 0.0032, 28, 8, mddkXform{
		rx:     0.62,
		ry:     cubeYaw,
		rz:     0.28,
		offset: cubeXF.offset,
	})
	ti.addTorusYX(mddkVec3{}, 0.052, 0.0028, 28, 8, mddkXform{
		rx:     -0.55,
		ry:     cubeYaw + 0.9,
		rz:     -0.42,
		offset: cubeXF.offset,
	})

	// --- Optional Engraved Pedestal Dock ---
	if !opts.Dock {
		return
	}

	// Stepped octagonal matte-gunmetal pedestal base.
	gm.addCylinderYX(mddkVec3{0, 0.012, 0}, 0.118, 0.108, 0.024, 8, true, true, mddkXform{})
	gm.addCylinderYX(mddkVec3{0, 0.036, 0}, 0.094, 0.082, 0.024, 8, true, true, mddkXform{})
	// Brushed titanium upper collar ring.
	ti.addCylinderYX(mddkVec3{0, 0.054, 0}, 0.084, 0.076, 0.012, 8, true, true, mddkXform{})

	// 4 radial stabilizer buttresses around the pedestal.
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bxf := mddkXform{ry: a}
		gm.addBoxX(mddkVec3{0, 0.026, 0.094}, mddkVec3{0.024, 0.038, 0.034}, bxf)
		ti.addBoxX(mddkVec3{0, 0.046, 0.088}, mddkVec3{0.016, 0.008, 0.028}, bxf)
		gd.addBoxX(mddkVec3{0, 0.024, 0.112}, mddkVec3{0.010, 0.018, 0.004}, bxf)
	}

	// Recessed emitter well: dark glass base, gold induction coils, translucent emitter lens, glowing levitation ring.
	sc.addCylinderYX(mddkVec3{0, 0.060, 0}, 0.062, 0.062, 0.004, 24, true, true, mddkXform{})
	gd.addRingYX(mddkVec3{0, 0.063, 0}, 0.048, 0.058, 0.004, 24, mddkXform{})
	em.addRingYX(mddkVec3{0, 0.064, 0}, 0.034, 0.043, 0.004, 24, mddkXform{})
	cr.addCylinderYX(mddkVec3{0, 0.066, 0}, 0.032, 0.026, 0.008, 24, true, true, mddkXform{})

	// Subtle translucent energy projection cone linking pedestal emitter to floating holocron.
	cr.addCylinderYX(mddkVec3{0, 0.082, 0}, 0.036, 0.018, 0.024, 20, false, false, mddkXform{})

	// Front engraved status plaque & accent LEDs on the pedestal apron.
	ti.addBox(mddkVec3{0, 0.022, 0.106}, mddkVec3{0.048, 0.016, 0.006})
	for i := -1; i <= 1; i++ {
		ac.addBox(mddkVec3{float64(i) * 0.012, 0.022, 0.110}, mddkVec3{0.006, 0.004, 0.003})
	}
}
